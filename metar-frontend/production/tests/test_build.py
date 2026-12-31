from __future__ import annotations

import json
import hashlib
import re
import base64
import os
import sys
import subprocess
import struct
import tempfile
import unittest
from html.parser import HTMLParser
from pathlib import Path
from xml.etree import ElementTree as ET

ROOT = Path(__file__).resolve().parents[1]


class InitialDOM(HTMLParser):
    """Inspect painted markup, excluding inert templates and no-script fallback."""
    def __init__(self):
        super().__init__()
        self.inert = 0
        self.elements = []

    def handle_starttag(self, tag, attrs):
        if tag in ('noscript', 'template'):
            self.inert += 1
        if not self.inert:
            self.elements.append((tag, dict(attrs)))

    def handle_endtag(self, tag):
        if tag in ('noscript', 'template'):
            self.inert -= 1


class ProductionBuildTest(unittest.TestCase):
    def test_every_entry_has_full_anonymous_first_paint_without_javascript(self):
        with tempfile.TemporaryDirectory() as temp:
            output = Path(temp) / 'dist'
            subprocess.run([sys.executable, str(ROOT / 'build.py'), '--output', str(output)], check=True)
            ico = (ROOT / 'src/favicon.ico').read_bytes()
            self.assertEqual(ico, (output / 'assets/favicon.ico').read_bytes())
            digest = hashlib.sha256(ico).hexdigest()[:12]
            icon_href = f'/metar-assets/metar-m-{digest}.ico'
            self.assertEqual(ico, (output / f'assets/metar-m-{digest}.ico').read_bytes())
            self.assertEqual((0, 1, 6), struct.unpack_from('<HHH', ico))
            for i, size in enumerate((16, 32, 48, 64, 128, 256)):
                w, h, _, _, planes, depth, length, start = struct.unpack_from('<BBBBHHII', ico, 6 + 16 * i)
                self.assertEqual((size, size, 1, 32), (w or 256, h or 256, planes, depth))
                png = ico[start:start + length]
                self.assertEqual((size, size, 8, 6), struct.unpack_from('>IIBB', png, 16))
            self.assertEqual(png, (output / f'assets/metar-m-{digest}.png').read_bytes())
            for path in output.rglob('*.html'):
                source = path.read_text()
                dom = InitialDOM()
                dom.feed(source)
                elements = dom.elements
                icons = [(a.get('href'), a.get('type')) for tag, a in elements
                         if tag == 'link' and 'icon' in a.get('rel', '').lower().split()]
                self.assertEqual([(icon_href, 'image/x-icon')], icons, path)
                self.assertEqual(1, sum(tag == 'script' and a.get('type') == 'module' and
                                        a.get('src', '').startswith('/metar-assets/native-favicon.js?v=')
                                        for tag, a in elements), path)
                for tag in ('header', 'main', 'nav'):
                    self.assertTrue(any(name == tag for name, _ in elements), (path, tag))
                self.assertFalse(any(attrs.get('id') == 'community-sidebar' for _, attrs in elements), path)
                logos = [attrs for tag, attrs in elements if tag == 'img' and attrs.get('class') == 'brand-logo']
                self.assertEqual([('/metar-assets/brand-logo.jpg', None)],
                                 [(logo.get('src'), logo.get('srcset')) for logo in logos], path)
                self.assertTrue(any(attrs.get('class') == 'page-loading' for _, attrs in elements), path)
                self.assertTrue(any('data-loading-recovery' in attrs for _, attrs in elements), path)
                self.assertTrue(any(attrs.get('href') == '/latest' for _, attrs in elements), path)
                self.assertFalse(any(name == 'article' or 'data-pulse-core' in attrs for name, attrs in elements), path)
                self.assertNotIn('/admin/dashboard', source)
                self.assertIn('id="metar-loading-template"', source)
                self.assertLess(source.index('/metar-assets/loading.js'), source.index('/metar-assets/app.js'))
                # Searchable prose remains available with JS disabled, not as the loading UI.
                if path.name == 'latest.html':
                    self.assertIn('<noscript><section class="page-inner seo-fallback"><h1>最新讨论</h1>', source)
            self.assertTrue((output / 'assets/loading.js').is_file())
            self.assertTrue((output / 'assets/discussion-stream.js').is_file())
            self.assertLess(source.index('/metar-assets/discussion-stream.js'), source.index('/metar-assets/app.js'))

    @unittest.skipUnless(os.name == 'posix', 'umask and Unix file permissions require a POSIX host')
    def test_private_deployment_umask_keeps_public_assets_readable(self):
        with tempfile.TemporaryDirectory() as temp:
            output = Path(temp) / "dist"
            subprocess.run([sys.executable, str(ROOT / "build.py"), "--output", str(output)],
                           check=True, preexec_fn=lambda: os.umask(0o077))
            for path in [output, *output.rglob("*")]:
                self.assertEqual(0o755 if path.is_dir() else 0o644, path.stat().st_mode & 0o777)

    def test_build_is_separate_from_prototype_and_contains_no_mock_markers(self):
        with tempfile.TemporaryDirectory() as temp:
            output = Path(temp) / "dist"
            subprocess.run([sys.executable, str(ROOT / "build.py"), "--output", str(output)], check=True)
            info = json.loads((output / "BUILD_INFO.json").read_text(encoding="utf-8"))
            self.assertEqual("production", info["kind"])
            self.assertFalse(info["mockData"])
            combined = "\n".join(path.read_text(encoding="utf-8") for path in output.rglob("*") if path.is_file() and path.suffix not in (".webp", ".ico", ".jpg", ".png"))
            for marker in ("SEED_POSTS", "CANDIDATES", "演示身份", "未发送到线上", "X-Pulse-Signature", "New-Api-User"):
                self.assertNotIn(marker, combined)
            self.assertIn("/answer/api/v1", (output / "runtime-config.js").read_text(encoding="utf-8"))
            self.assertIn("/metar-assets/app.js", (output / "index.html").read_text(encoding="utf-8"))
            # Keep the old SVG available for previously cached documents.
            self.assertTrue((output / "assets/favicon.svg").is_file())
            self.assertTrue((output / "assets/lobby.js").is_file())
            for name in ('community-download-qr.png', 'community-android.webp'):
                self.assertEqual((ROOT / 'src/images' / name).read_bytes(), (output / 'assets' / name).read_bytes())
            app = (output / "assets/app.js").read_text(encoding="utf-8")
            self.assertNotIn("__LOBBY_VERSION__", app)
            self.assertIn(".lobby-panel", (output / "assets/app.css").read_text(encoding="utf-8"))
            self.assertNotIn("data-lobby-seq", (output / "index.html").read_text(encoding="utf-8"))
            # The browser icon and visible logo must contain the supplied artwork,
            # not an independently maintained drawing or an external SVG image URL.
            brand = (ROOT / "src/images/brand-logo.jpg").read_bytes()
            self.assertEqual(brand, (output / "assets/brand-logo.jpg").read_bytes())
            self.assertEqual((ROOT.parent / "shared/brand-original.jpg").read_bytes(), brand)
            # Theme work must not silently replace both the source and the published logo.
            self.assertEqual(hashlib.sha256(brand).hexdigest(),
                             "2c029bbe4d1420de680ca50133aab65c40c5ba160a161793c1beb1221ae80433")
            icon = ET.fromstring((output / "assets/favicon.svg").read_text())
            embedded = icon.find('{http://www.w3.org/2000/svg}image').get('href')
            self.assertEqual(brand, base64.b64decode(embedded.split(',', 1)[1]))
            index = (output / "index.html").read_text(encoding="utf-8")
            self.assertIn("/metar-assets/avatars.js", index)
            self.assertLess(index.index("/metar-assets/avatars.js"), index.index("/metar-assets/app.js"))
            self.assertTrue((output / "assets/avatars.js").is_file())
            self.assertTrue((output / "assets/router.js").is_file())
            self.assertTrue((output / "assets/route-policy.js").is_file())
            self.assertTrue((output / "assets/theme.js").is_file())
            self.assertTrue((output / "assets/sidebar.js").is_file())
            self.assertLess(index.index("/metar-assets/sidebar.js"), index.index("/metar-assets/app.css"))
            self.assertTrue((output / "assets/pulse-core.js").is_file())
            self.assertTrue((output / "assets/pulse-core.css").is_file())
            self.assertNotIn("/metar-assets/pulse-core.js", index)
            for feature in ("admin-periods", "admin-pulse", "growth-presentation", "growth"):
                self.assertTrue((output / f"assets/{feature}.js").is_file())
                self.assertNotIn(f"/metar-assets/{feature}.js", index)
            self.assertLess(index.index("/metar-assets/theme.js"), index.index("/metar-assets/app.css"))
            self.assertLess(index.index("/metar-assets/route-policy.js"), index.index("/metar-assets/router.js"))
            self.assertLess(index.index("/metar-assets/router.js"), index.index("/metar-assets/app.js"))
            self.assertTrue((output / "assets/i18n.js").is_file())
            self.assertLess(index.index("/metar-assets/i18n.js"), index.index("/metar-assets/adapters.js"))
            self.assertNotIn('style="', (output / "assets/app.js").read_text(encoding="utf-8"))
            self.assertIn('data-action="skip"', (output / "index.html").read_text(encoding="utf-8"))

    def test_community_extensions_have_matching_digests_and_lazy_entry_points(self):
        with tempfile.TemporaryDirectory() as tmp:
            dist = Path(tmp) / 'site'
            subprocess.run([sys.executable, str(ROOT / 'build.py'), '--output', str(dist)], check=True)
            index = (dist / 'index.html').read_text(encoding='utf-8')
            script = (dist / 'assets/app.js').read_text(encoding='utf-8')
            versions = json.loads(re.search(r'const assetVersions = (\{[^;]+\});', script).group(1))
            self.assertNotIn('BUILD_ASSET_VERSIONS', script)
            packet = 'newyear-red-packet.js'
            self.assertNotIn(packet, index)
            self.assertEqual(versions[packet], hashlib.sha256((dist / 'assets' / packet).read_bytes()).hexdigest()[:16])
            for component in ('MetarShowcase', 'MetarSpotlight', 'MetarCreators'):
                self.assertIn(component, (dist / 'assets/creators.js').read_text(encoding='utf-8'))
            for name in ('search-v2', 'knowledge-v2', 'creators', 'marketplace', 'connect', 'connect-market', 'connect-assistant'):
                self.assertNotIn('/metar-assets/' + name + '.js', index)
                for f in (name + '.js', ('marketplace-v2' if name == 'marketplace' else name) + '.css'):
                    self.assertEqual(versions[f], hashlib.sha256((dist / 'assets' / f).read_bytes()).hexdigest()[:16])
            for name in ('app.js', 'intents.js', 'home-v2.js', 'adapters.js', 'app.css'):
                self.assertIn(name + '?v=' + hashlib.sha256((dist / 'assets' / name).read_bytes()).hexdigest()[:16], index)

    def test_rollout_rejects_stale_entry_and_missing_or_changed_lazy_resources(self):
        sys.path.insert(0, str(ROOT))
        try:
            from build import verify_build
        finally:
            sys.path.pop(0)
        with tempfile.TemporaryDirectory() as tmp:
            site = Path(tmp) / 'site'
            subprocess.run([sys.executable, str(ROOT / 'build.py'), '--output', str(site), '--verify'], check=True)
            digest = hashlib.sha256((site / 'assets/favicon.ico').read_bytes()).hexdigest()[:12]
            latest = site / 'seo/latest.html'
            original = latest.read_bytes()
            for competitor in [b'<link rel="shortcut ICON" href="/black.ico">', b'<link rel="mask-icon" href="/mask.svg">']:
                latest.write_bytes(original.replace(b'</head>', competitor + b'</head>'))
                with self.assertRaisesRegex(ValueError, 'competing community favicon'):
                    verify_build(site)
            latest.write_bytes(original)
            for name in ('index.html', 'seo/latest.html', 'seo/knowledge.html', 'shell.html',
                         f'assets/metar-m-{digest}.ico', f'assets/metar-m-{digest}.png', 'assets/native-favicon.js',
                         'assets/creators.js', 'assets/newyear-red-packet.js', 'assets/knowledge-v2.css', 'assets/favicon.ico',
                         'assets/community-download-qr.png', 'assets/community-android.webp',
                         'assets/community-greeting.js', 'assets/community-greeting.css',
                         'assets/greeting-2027-packet.webp', 'assets/greeting-2027-greeting.jpg'):
                with self.subTest(file=name):
                    target = site / name
                    original = target.read_bytes()
                    if name == 'seo/latest.html':
                        target.write_bytes(original.replace(b'metar-m-', b'metar-m-stale-'))
                    elif name.endswith('.html'):
                        target.write_bytes(original.replace(b'app.js?v=', b'app.js?v=stale-'))
                    elif name.endswith('.css'):
                        target.unlink()
                    else:
                        target.write_bytes(original + b'// stale')
                    with self.assertRaises(ValueError):
                        verify_build(site)
                    target.write_bytes(original)
            verify_build(site)

    def test_javascript_syntax(self):
        subprocess.run(["node", "--check", str(ROOT / "src/loading.js")], check=True)
        subprocess.run(["node", "--check", str(ROOT / "src/i18n.js")], check=True)
        subprocess.run(["node", "--check", str(ROOT / "src/adapters.js")], check=True)
        subprocess.run(["node", "--check", str(ROOT / "src/avatars.js")], check=True)
        subprocess.run(["node", "--check", str(ROOT / "src/router.js")], check=True)
        subprocess.run(["node", "--check", str(ROOT / "src/app.js")], check=True)
        subprocess.run(["node", "--check", str(ROOT / "src/pulse-core.js")], check=True)
        subprocess.run(["node", "--check", str(ROOT / "src/admin-pulse.js")], check=True)

    def test_ui_state_regressions(self):
        source = (ROOT / "src/app.js").read_text(encoding="utf-8")
        theme_line = next(line for line in source.splitlines() if "action === 'theme'" in line)
        self.assertIn("setTheme", theme_line)
        self.assertNotIn("navigate", theme_line)
        self.assertIn('data-action="retry-identity"', source)
        self.assertIn("currentUserState === 'unavailable'", source)
        self.assertIn("MetarSidebar?.closeMobile()", source)
        sidebar = (ROOT / "src/sidebar.js").read_text(encoding="utf-8")
        self.assertIn("setAttribute('aria-expanded', String(state.expanded))", sidebar)
        self.assertNotIn("behavior: 'instant'", source)

    def test_runtime_config_has_no_secret_fields(self):
        config = json.loads((ROOT / "config.production.json").read_text(encoding="utf-8"))
        forbidden_keys = {"secret", "password", "api_key", "cookie", "dsn", "signature"}
        normalized_keys = {key.lower() for key in config}
        self.assertTrue(forbidden_keys.isdisjoint(normalized_keys))
        serialized = json.dumps(config).lower()
        for marker in ("x-pulse-signature", "new-api-user", "begin private key"):
            self.assertNotIn(marker, serialized)
        self.assertEqual("/users/account-recovery", config["answerPasswordResetPath"])


if __name__ == "__main__":
    unittest.main()
