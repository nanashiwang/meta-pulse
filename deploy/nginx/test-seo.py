#!/usr/bin/env python3
"""Exercise the real gateway against built public assets in an isolated container."""
import hashlib
import http.client
import gzip
import ssl
import subprocess
import tempfile
import time
import uuid
from pathlib import Path
from xml.etree import ElementTree as ET

ROOT = Path(__file__).resolve().parents[2]
DIST = ROOT / 'sites/blog/docs/.vitepress/dist'


def run(*args):
    return subprocess.check_output(args, text=True, stderr=subprocess.STDOUT).strip()


def main():
    if not (DIST / 'metar/sitemap-site.xml').exists():
        raise SystemExit('Run make build-blog build-community first')
    name = 'metar-seo-test-' + uuid.uuid4().hex[:8]
    with tempfile.TemporaryDirectory(prefix='metar-seo-') as temp:
        cert = Path(temp) / 'live/metarhub.com'
        cert.mkdir(parents=True)
        run('openssl', 'req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '1',
            '-subj', '/CN=localhost', '-addext', 'subjectAltName=DNS:localhost',
            '-keyout', str(cert / 'privkey.pem'), '-out', str(cert / 'fullchain.pem'))
        context = ssl.create_default_context(cafile=str(cert / 'fullchain.pem'))
        # Echo only fixture headers from a local backend, exercising the actual
        # gateway Cookie boundary without a real Answer session or credentials.
        fixture_config = Path(temp) / 'gateway.conf'
        fixture_config.write_text((ROOT / 'deploy/nginx/meta-pulse.conf').read_text()
            .replace('server forum:80;', 'server forum:8080;')
            .replace('set $intel_upstream http://intel-api:8090;', 'set $intel_upstream http://127.0.0.1:8080;')
            + '\nserver { listen 8080; client_max_body_size 0; add_header X-Frame-Options DENY always; location / { return 200 "$http_cookie|$http_new_api_user|$http_x_pulse_signature|$http_authorization"; } }\n')
        try:
            run('docker', 'run', '-d', '--rm', '--name', name, '--add-host', 'forum:127.0.0.1',
                '-p', '127.0.0.1::443', '-p', '127.0.0.1::80',
                '-v', str(fixture_config) + ':/etc/nginx/conf.d/default.conf:ro',
                '-v', temp + ':/etc/letsencrypt:ro', '-v', str(DIST) + ':/var/www/blog:ro',
                'nginx:1.27-alpine')
            port = int(run('docker', 'port', name, '443/tcp').rsplit(':', 1)[1])
            http_port = int(run('docker', 'port', name, '80/tcp').rsplit(':', 1)[1])

            def get(path, user_agent='Mozilla/5.0', host='metarhub.com', method='GET', https=True, request_headers=None, binary=False, request_body=None):
                conn = (http.client.HTTPSConnection('localhost', port, context=context, timeout=5)
                        if https else http.client.HTTPConnection('localhost', http_port, timeout=5))
                try:
                    conn.request(method, path, body=request_body, headers={'Host': host, 'User-Agent': user_agent, **(request_headers or {})})
                    res = conn.getresponse()
                    headers = dict(res.getheaders())
                    headers['_frame_headers'] = [v for k, v in res.getheaders() if k.lower() == 'x-frame-options']
                    body = res.read()
                    headers['_wire_bytes'] = len(body)
                    if headers.get('Content-Encoding') == 'gzip':
                        body = gzip.decompress(body)
                    return res.status, headers, body if binary else body.decode()
                finally:
                    conn.close()

            for attempt in range(30):
                try:
                    if get('/')[0] == 200:
                        break
                except (ConnectionError, OSError):
                    pass
                time.sleep(.1)
            else:
                raise AssertionError('Gateway failed to become ready')
            regular = get('/')
            assert regular[1].get('Referrer-Policy') == 'strict-origin-when-cross-origin'
            assert get('/search?q=sample')[1].get('Referrer-Policy') == 'strict-origin-when-cross-origin'
            for path in ('/connect', '/connect/', '/connect?mode=admin', '/connect?admin_consent=fixture',
                         '/connect?consent=fixture', '/connect/market', '/connect/assistant'):
                status, headers, body = get(path)
                assert status == 200 and headers.get('Referrer-Policy') == 'no-referrer', path
                assert '<meta name="referrer"' not in body.lower(), path
                assert headers.get('X-Robots-Tag') == 'noindex, nofollow', path
            for path in ['/', '/latest', '/latest/', '/discover', '/discover/', '/questions', '/questions/']:
                for method in ['GET', 'HEAD']:
                    status, headers, body = get(path + '?order=unanswered&page=2', method=method)
                    assert status == 200 and 'Location' not in headers, (path, status)
                    if method == 'GET':
                        assert '/metar-assets/app.js' in body and 'https://metarhub.com/' in body
            assert get('/questions/42')[2] == '|||'  # details still use Answer
            assert get('/questions/ask')[2] == '|||'
            # Real request bodies cross the production upload location. The
            # fixture echoes identity; Answer retains actual file validation.
            upload_headers = {'Cookie': 'visit=fixture; unrelated=secret',
                              'Authorization': 'fixture-token', 'New-Api-User': '999',
                              'X-Pulse-Signature': 'forged'}
            boundary = 'metar-upload-test'
            upload_headers['Content-Type'] = f'multipart/form-data; boundary={boundary}'
            prefix = (f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="fixture.bin"\r\n'
                      'Content-Type: application/octet-stream\r\n\r\n').encode()
            suffix = f'\r\n--{boundary}--\r\n'.encode()
            for size in [1024, 2 * 1024 * 1024, 10 * 1024 * 1024]:
                status, _, body = get('/answer/api/v1/file', method='POST',
                    request_headers=upload_headers, request_body=prefix + b'x' * size + suffix)
                assert status == 200 and body == 'visit=fixture|||fixture-token', (size, status, body[:100])
            assert get('/answer/api/v1/file', method='POST',
                       request_headers={'Content-Length': str(11 * 1024 * 1024 + 1)})[0] == 413
            assert get('/answer/api/v1/question', method='POST',
                       request_headers={'Content-Length': str(2 * 1024 * 1024)})[0] == 413

            visitor = 'a' * 64
            boundary_headers = {'Cookie': 'visit=test-session; metar_ops=' + visitor + '; secret=unrelated',
                                'Authorization': 'Bearer fixture', 'New-Api-User': '999', 'X-Pulse-Signature': 'forged'}
            status, headers, body = get('/answer/api/v1/metar/analytics/anonymous', request_headers=boundary_headers)
            assert status == 200 and body == 'visit=test-session; metar_ops=' + visitor + '|||Bearer fixture', body
            assert headers.get('X-Robots-Tag') == 'noindex, nofollow'
            assert get('/answer/api/v1/user/info', request_headers=boundary_headers)[2] == 'visit=test-session|||Bearer fixture'
            for path in ['/users/settings/profile', '/users/settings/notify', '/users/settings/account', '/users/settings/interface', '/users/notifications/inbox', '/users/notifications/inbox/posts', '/users/notifications/inbox/invites', '/users/notifications/inbox/votes', '/users/notifications/inbox/all', '/users/notifications/inbox?filter=comments', '/users/notifications/achievement', '/badges', '/badges/Ab12']:
                status, headers, body = get(path, request_headers=boundary_headers)
                assert status == 200 and body == 'visit=test-session|||Bearer fixture', (path, body)
                assert headers['_frame_headers'] == ['SAMEORIGIN'], (path, headers)
                assert headers.get('Content-Security-Policy') == "frame-ancestors 'self'", (path, headers)
                assert headers.get('Cache-Control') == 'no-store', (path, headers)
            for path in ['/users/login', '/admin/users', '/questions/42', '/users/settings/custom-plugin']:
                assert get(path)[1].get('Content-Security-Policy') != "frame-ancestors 'self'", path

            intel_headers = {'Authorization': 'Bearer fixture', 'New-Api-User': '999', 'X-Pulse-Signature': 'forged'}
            status, _, body = get('/metar/api/intel/v1/home', request_headers=intel_headers)
            assert status == 200 and body.split('|')[-1] == '', (status, body)
            boundary_headers['Cookie'] = 'visit=test-session; metar_ops=invalid; secret=unrelated'
            assert get('/answer/api/v1/metar/analytics/anonymous', request_headers=boundary_headers)[2] == 'visit=test-session|||Bearer fixture'
            # Native Answer and browsers without an explicit icon use this root
            # fallback. It must work even with the Answer backend unavailable.
            status, headers, icon = get('/favicon.ico', binary=True)
            assert status == 200 and headers['Content-Type'] == 'image/x-icon'
            assert icon == (DIST / 'metar/assets/favicon.ico').read_bytes()
            assert icon[:4] == b'\x00\x00\x01\x00'
            assert headers['Cache-Control'] == 'no-cache'
            assert headers['X-Content-Type-Options'] == 'nosniff'
            assert 'Strict-Transport-Security' in headers
            assert get('/favicon.ico', request_headers={'If-None-Match': headers['ETag']})[0] == 304
            assert get('/favicon.ico', method='HEAD')[0] == 200
            assert get('/metar-assets/favicon.svg')[0] == 200
            digest = hashlib.sha256(icon).hexdigest()[:12]
            icon_href = f'/metar-assets/metar-m-{digest}.ico'
            assert get('/metar-assets/favicon.ico?v=92ba9f9d8e35', binary=True)[2] == icon
            status, headers, touch = get(f'/metar-assets/metar-m-{digest}.png', binary=True)
            assert status == 200 and headers['Content-Type'] == 'image/png' and icon.endswith(touch)
            status, headers, versioned_icon = get(icon_href, binary=True)
            assert status == 200 and versioned_icon == icon and headers['Content-Type'] == 'image/x-icon'
            for route in ['/', '/latest', '/download', '/blog/']:
                assert f'href="{icon_href}"' in get(route)[2], route
            status, headers, logo = get('/metar-assets/brand-logo.jpg', binary=True)
            assert status == 200 and headers['Content-Type'] == 'image/jpeg'
            assert logo == (ROOT / 'metar-frontend/production/src/images/brand-logo.jpg').read_bytes()
            for page_path in DIST.rglob('*.html'):
                if 'metar' not in page_path.relative_to(DIST).parts:
                    assert f'href="{icon_href}"' in page_path.read_text(), page_path
                    if 'class="VPNavBarTitle' in page_path.read_text():
                        assert 'src="/metar-assets/brand-logo.jpg"' in page_path.read_text(), page_path
            for asset in ['/metar-assets/app.js', '/metar-assets/app.css', '/blog/']:
                plain = get(asset)
                compressed = get(asset, request_headers={'Accept-Encoding':'gzip'})
                assert compressed[0] == plain[0] == 200
                assert compressed[1].get('Content-Encoding') == 'gzip', asset
                assert 'Accept-Encoding' in compressed[1].get('Vary', ''), asset
                assert compressed[2] == plain[2], asset
                assert compressed[1]['_wire_bytes'] < plain[1]['_wire_bytes'] * .5, asset
                if asset.startswith('/metar-assets/'):
                    assert compressed[1]['Cache-Control'] == 'no-cache'
                    assert get(asset, request_headers={'If-None-Match':plain[1]['ETag']})[0] == 304
                print(f'Static transfer {asset}: {plain[1]["_wire_bytes"]} -> {compressed[1]["_wire_bytes"]} bytes')
            assert '<h1>METAR 元衡社区</h1>' in regular[2]
            assert 'google-site-verification' in regular[2]
            assert 'X-Robots-Tag' not in regular[1]
            for bot in ['Googlebot', 'Baiduspider', 'bingbot']:
                assert get('/', bot)[2] == regular[2], bot
            for path in ['/me', '/me/notifications', '/me/bookmarks', '/pulse', '/pulse?code=test', '/status', '/chat', '/settings/binding/', '/admin/pulse', '/admin/operations', '/search?q=hello', '/login']:
                status, headers, body = get(path)
                assert status == 200, (path, status)
                assert headers.get('X-Robots-Tag') == 'noindex, nofollow', (path, headers)
                assert 'rel="canonical"' not in body, path
            # These native/API routes are proxied; the fixture has no Answer backend,
            # but the edge must still apply noindex, including allowed render resources.
            for path in ['/users/login', '/users/register', '/users/account-recovery',
                         '/answer/api/v1/siteinfo', '/answer/api/v1/tag?name=develop',
                         '/answer/api/v1/tags?tags=ai', '/answer/api/v1/user/info']:
                assert get(path)[1].get('X-Robots-Tag') == 'noindex, nofollow', path
            status, headers, _ = get('/question/123?tracking=x')
            assert status == 200
            assert headers.get('Link') == '<https://metarhub.com/questions/123>; rel="canonical"', headers
            assert 'X-Robots-Tag' not in headers
            status, headers, body = get('/sitemap-site.xml')
            assert status == 200 and 'xml' in headers['Content-Type']
            for node in ET.fromstring(body).findall('.//{*}loc'):
                if node.text.endswith(('/questions', '/tags')):
                    continue  # owned by Answer, deliberately unavailable in this fixture
                status, headers, page = get(node.text.removeprefix('https://metarhub.com'))
                assert status == 200, node.text
                assert 'noindex' not in headers.get('X-Robots-Tag', '').lower(), node.text
                assert 'noindex' not in page.lower(), node.text
            for path in ['/topics?view=tags', '/topics?view=tags&page=2']:
                status, headers, page = get(path, 'Googlebot')
                assert status == 200 and 'noindex' not in page.lower(), path
                assert 'X-Robots-Tag' not in headers, path
            status, headers, body = get('/blog/sitemap.xml')
            assert status == 200 and 'xml' in headers['Content-Type']
            for node in ET.fromstring(body).findall('.//{*}loc'):
                assert node.text.startswith('https://metarhub.com/blog/'), node.text
                route = node.text.removeprefix('https://metarhub.com')
                status, _, page = get(route)
                assert status == 200, route
                assert 'rel="canonical" href="' + node.text + '"' in page, route
            robots = get('/robots.txt')
            assert robots[0] == 200 and 'text/plain' in robots[1]['Content-Type']
            assert robots[2].count('Sitemap: ') == 3
            for path in ['/blog/missing-page', '/blog/metar/index.html', '/blog/metar/seo/latest.html']:
                assert get(path)[0] == 404, path
            assert get('/', host='www.metarhub.com')[0] == 301
            assert get('/', host='www.metarhub.com', method='HEAD')[0] == 301
            assert get('/', host='www.metarhub.com', method='POST')[0] == 308
            assert get('/', host='www.metarhub.com')[1]['Location'] == 'https://metarhub.com/'
            for method, expected in [('GET', 301), ('HEAD', 301), ('POST', 308)]:
                status, headers, _ = get('/latest?page=2', method=method, https=False)
                assert status == expected, (method, status)
                assert headers['Location'] == 'https://metarhub.com/latest?page=2'
            for https in (True, False):
                status, headers, body = get('/baidu_verify_codeva-5q1djDn6Ob.html', https=https)
                assert status == 200
                assert body == '551f5710c78ce8db2eccdddbe4b36993'
                assert headers.get('X-Robots-Tag') == 'noindex, nofollow'
            assert get('/baidu_verify_unrelated.html', https=False)[0] == 301
            print('SEO gateway: bot parity, public HTML, canonical, private noindex, sitemap URLs, 404 and www redirect passed')
        finally:
            subprocess.run(['docker', 'rm', '-f', name], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)


if __name__ == '__main__':
    main()
