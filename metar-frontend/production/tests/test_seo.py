import sys
import re
import tempfile
import unittest
from pathlib import Path
from xml.etree import ElementTree as ET

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT))
from build import build


class SearchAssetsTest(unittest.TestCase):
    def test_public_html_and_sitemaps_without_private_content(self):
        with tempfile.TemporaryDirectory() as temp:
            output = Path(temp) / 'dist'
            build(output, ROOT / 'config.production.json')
            homepage = (output / 'index.html').read_text()
            self.assertIn('<h1>METAR 元衡社区</h1>', homepage)
            self.assertIn('href="/latest"', homepage)
            self.assertIn('href="/blog/guides/"', homepage)
            self.assertEqual(1, homepage.count('rel="canonical"'))
            self.assertIn('href="https://metarhub.com/"', homepage)
            self.assertTrue((output / 'seo/latest.html').exists())
            self.assertIn('href="https://metarhub.com/"', (output / 'seo/latest.html').read_text())
            self.assertNotIn('rel="canonical"', (output / 'shell.html').read_text())
            entries = ET.parse(output / 'sitemap-site.xml').findall('.//{*}loc')
            urls = [entry.text for entry in entries]
            self.assertIn('https://metarhub.com/', urls)
            self.assertNotIn('https://metarhub.com/latest', urls)
            self.assertNotIn('https://metarhub.com/questions', urls)
            self.assertEqual(len(urls), len(set(urls)))
            for url in urls:
                self.assertTrue(url.startswith('https://metarhub.com/'))
                self.assertNotRegex(url, r'/(?:me|admin|pulse|settings|search|login)(?:/|$)')
            for route, heading in (('tos', '服务条款'), ('privacy', '隐私政策')):
                self.assertIn('https://metarhub.com/' + route, urls)
                self.assertIn('<h1>' + heading + '</h1>', (output / 'seo' / (route + '.html')).read_text())
            legal = (output / 'assets/legal.js').read_text()
            self.assertIn('window.MetarLegal', legal)
            self.assertIn('<h1>服务条款</h1>', legal)
            self.assertIn('<h1>隐私政策</h1>', legal)
            robots = (output / 'robots.txt').read_text()
            for sitemap in ['/sitemap.xml', '/sitemap-site.xml', '/blog/sitemap.xml']:
                self.assertIn('Sitemap: https://metarhub.com' + sitemap, robots)
            self.assertNotIn('Disallow: /metar-assets', robots)
            self.assertNotIn('Disallow: /questions', robots)

    def test_initial_topnav_matches_app_topbar(self):
        # The static shell paints before app.js boots; a shorter nav makes entries "load late".
        shell = (ROOT / 'src/loading-shell.html').read_text()
        app = (ROOT / 'src/app.js').read_text()
        initial = re.search(r'<nav class="topnav".*?</nav>', shell, re.S).group(0)
        topbar = re.search(r'<nav class="topnav".*?</nav>', app, re.S).group(0)
        tools = re.search(r'const TOOLS = Object.freeze\(\[(.*?)\]\);', app, re.S).group(1)
        expected = re.findall(r"link\('(/[^']*)'", topbar) + ['/tools'] + re.findall(r"path: '(/[^']*)'", tools)
        self.assertEqual(sorted(set(expected)), sorted(set(re.findall(r'href="(/[^"]*)"', initial))))
        self.assertIn('class="topnav-menu"', initial)
        self.assertIn('href="/download" class="client-entry"', shell)
        self.assertIn('href="/download" data-router class="client-entry"', app)

    def test_render_resources_are_crawlable_but_private_apis_are_not(self):
        rules = []
        for line in (ROOT / 'src/robots.txt').read_text().splitlines():
            directive, _, value = line.partition(':')
            if directive in ('Allow', 'Disallow'):
                rules.append((directive, value.strip()))

        def allowed(path):
            matches = []
            for directive, value in rules:
                end = value.endswith('$')
                pattern = re.escape(value[:-1] if end else value).replace(r'\*', '.*')
                if re.match('^' + pattern + ('$' if end else ''), path):
                    matches.append((len(value), directive == 'Allow'))
            return max(matches, default=(0, True))[1]

        for endpoint in ('question/page', 'question/info', 'answer/page', 'tags/page',
                         'siteinfo', 'tag', 'tags'):
            path = '/answer/api/v1/' + endpoint
            self.assertTrue(allowed(path), path)
            self.assertTrue(allowed(path + '?page=1&page_size=20&order=active'), path)
            self.assertFalse(allowed(path + '/private'), path)
            self.assertFalse(allowed(path + '-private'), path)
        for path in ('/answer/api/v1/user/info', '/answer/api/v1/notification/page',
                     '/answer/api/v1/question', '/answer/api/v1/siteinfo/write',
                     '/answer/api/v1/tags/following', '/answer/api/v1/tag/synonyms',
                     '/answer/admin', '/metar/api/pulse/summary',
                     '/metar/api/admin/pulse/settings'):
            self.assertFalse(allowed(path), path)
