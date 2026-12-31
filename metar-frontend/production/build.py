#!/usr/bin/env python3
"""Build the production METAR shell with no third-party build dependency."""
from __future__ import annotations

import argparse
import base64
import hashlib
import json
import re
import shutil
import struct
from html.parser import HTMLParser
from pathlib import Path

from seo import build_seo

ROOT = Path(__file__).resolve().parent
PROTOTYPE_ROOT = ROOT.parent
DOWNLOAD_IMAGES = ('community-download-qr.png', 'community-android.webp')
GREETING_IMAGES = tuple('greeting-2027-' + name for name in (
    'packet.webp', 'opened.webp', 'hills.webp', 'grain.png', 'greeting.jpg', 'postmark.png',
))
BANNED_PRODUCTION_MARKERS = (
    "metar-prototype",
    "SEED_POSTS",
    "CANDIDATES",
    "demo-content-",
    "演示身份",
    "未发送到线上",
    "X-Pulse-Signature",
    "New-Api-User",
    "PULSE_REWARD_RANDOM_SECRET",
)


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser()
    parser.add_argument("--output", type=Path, default=ROOT / "dist")
    parser.add_argument("--config", type=Path, default=ROOT / "config.production.json")
    parser.add_argument("--verify", action="store_true", help="Check shipped entry points and lazy assets")
    return parser.parse_args()


def load_config(path: Path) -> dict:
    config = json.loads(path.read_text(encoding="utf-8"))
    required = ("siteName", "answerApiBase", "answerLoginPath", "answerRegisterPath", "answerAskPath", "answerBindingPath", "blogBasePath")
    missing = [key for key in required if not config.get(key)]
    if missing:
        raise ValueError(f"production config missing: {', '.join(missing)}")
    for key in ("answerApiBase", "answerLoginPath", "answerRegisterPath", "answerPasswordResetPath", "answerAskPath", "answerSettingsPath", "answerBindingPath", "blogBasePath"):
        value = config.get(key, "")
        if value and (not value.startswith("/") or value.startswith("//") or "://" in value):
            raise ValueError(f"{key} must be a same-origin absolute path")
    for key in ("consoleUrl", "docsUrl", "statusUrl"):
        value = config.get(key, "")
        if value and not value.startswith("https://"):
            raise ValueError(f"{key} must be empty or HTTPS")
    return config


def favicon_assets() -> tuple[str, dict[str, bytes]]:
    """Keep the gateway fallback and expose the largest PNG for native touch icons."""
    ico = (ROOT / 'src/favicon.ico').read_bytes()
    sizes = (16, 32, 48, 64, 128, 256)
    offset = 6 + 16 * len(sizes)
    if len(ico) < offset or ico[:6] != struct.pack('<HHH', 0, 1, len(sizes)):
        raise ValueError('invalid community favicon directory')
    for i, size in enumerate(sizes):
        w, h, _, _, planes, depth, length, start = struct.unpack_from('<BBBBHHII', ico, 6 + 16 * i)
        png = ico[start:start + length]
        if ((w or 256, h or 256, planes, depth) != (size, size, 1, 32) or start != offset
                or len(png) != length or not png.startswith(b'\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR')
                or png[16:26] != struct.pack('>IIBB', size, size, 8, 6)):
            raise ValueError(f'invalid community favicon frame: {size}')
        offset += length
    name = 'metar-m-' + hashlib.sha256(ico).hexdigest()[:12]
    return name + '.ico', {'favicon.ico': ico, name + '.ico': ico, name + '.png': png}


class FaviconLinks(HTMLParser):
    def __init__(self):
        super().__init__()
        self.icons = []

    def handle_starttag(self, tag, attrs):
        if tag == 'link':
            link = dict(attrs)
            rel = (link.get('rel') or '').lower().split()
            if {'icon', 'mask-icon', 'apple-touch-icon', 'apple-touch-icon-precomposed'}.intersection(rel):
                self.icons.append(link)


def verify_build(output: Path) -> None:
    """Verify the public files from disk, including scripts loaded after navigation."""
    assets = output / "assets"
    for name in DOWNLOAD_IMAGES + GREETING_IMAGES:
        image = assets / name
        if not image.is_file() or image.read_bytes() != (ROOT / 'src/images' / name).read_bytes():
            raise ValueError('missing or stale download image')
    icon_name, icons = favicon_assets()
    for name, data in icons.items():
        if not (assets / name).is_file() or (assets / name).read_bytes() != data:
            raise ValueError("missing or stale community favicon")
    script = (assets / "app.js").read_bytes()
    manifest = re.search(rb"const assetVersions = (\{[^;]+\});", script)
    if manifest is None:
        raise ValueError("missing community asset manifest")
    versions = json.loads(manifest.group(1))
    files = {p.name for p in assets.iterdir() if p.suffix in (".js", ".css")}
    if not versions or files != set(versions) | {"app.js"}:
        raise ValueError("incomplete community assets")
    for name, expected in versions.items():
        data = (assets / name).read_bytes()
        if not data or hashlib.sha256(data).hexdigest()[:16] != expected:
            raise ValueError("community asset digest mismatch")
    versions["app.js"] = hashlib.sha256(script).hexdigest()[:16]
    for entry in [output / "index.html", output / "shell.html", *sorted((output / "seo").glob("*.html"))]:
        page = entry.read_text(encoding="utf-8")
        parser = FaviconLinks()
        parser.feed(page)
        if parser.icons != [{'rel': 'icon', 'href': '/metar-assets/' + icon_name, 'type': 'image/x-icon'}]:
            raise ValueError("stale or competing community favicon link")
        links = re.findall(r'\b(?:href|src)="/metar-assets/([^"?]+\.(?:js|css))(?:\?v=([^"&]+))?"', page)
        if not {"app.js", "app.css", "native-favicon.js"} <= {name for name, _ in links} or any(
            versions.get(name) != version for name, version in links
        ):
            raise ValueError("stale community entry point")


def build(output: Path, config_path: Path, verify: bool = False) -> None:
    config = load_config(config_path)
    sources = {
        "analytics": (ROOT / "src/analytics.js").read_text(encoding="utf-8"),
        "account-switch": (ROOT.parents[1] / "services/forum-plugin/user-center-pulse/account-switch.js").read_text(encoding="utf-8"),
        "analytics-client": (ROOT.parents[1] / "services/forum-plugin/user-center-pulse/analytics-client.js").read_text(encoding="utf-8"),
        "index": (ROOT / "src/index.html").read_text(encoding="utf-8"),
        "seo": (ROOT / "src/seo.js").read_text(encoding="utf-8"),
        "i18n": (ROOT / "src/i18n.js").read_text(encoding="utf-8"),
        "adapters": (ROOT / "src/adapters.js").read_text(encoding="utf-8"),
        "taxonomy": (ROOT / "src/taxonomy.js").read_text(encoding="utf-8"),
        "marketplace": (ROOT / "src/marketplace.js").read_text(encoding="utf-8"),
        "models": (ROOT / "src/models.js").read_text(encoding="utf-8"),
        "award-honors": (ROOT / "src/award-honors.js").read_text(encoding="utf-8"),
        "awards": (ROOT / "src/awards.js").read_text(encoding="utf-8"),
        "home-ads": (ROOT / "src/home-ads.js").read_text(encoding="utf-8"),
        "admin-publishing": (ROOT / "src/admin-publishing.js").read_text(encoding="utf-8"),
        "admin-models": (ROOT / "src/admin-models.js").read_text(encoding="utf-8"),
        "tools": (ROOT / "src/tools.js").read_text(encoding="utf-8"),
        "avatars": (ROOT / "src/avatars.js").read_text(encoding="utf-8"),
        "admin-periods": (ROOT / "src/admin-periods.js").read_text(encoding="utf-8"),
        "admin-pulse": (ROOT / "src/admin-pulse.js").read_text(encoding="utf-8"),
        "return-navigation": (ROOT.parents[1] / "services/forum-plugin/user-center-pulse/return-navigation.js").read_text(encoding="utf-8"),
        "router": (ROOT / "src/router.js").read_text(encoding="utf-8"),
        "route-policy": (ROOT / "src/route-policy.js").read_text(encoding="utf-8"),
        "theme": (ROOT / "src/theme.js").read_text(encoding="utf-8"),
        "sidebar": (ROOT / "src/sidebar.js").read_text(encoding="utf-8"),
        "discussion-stream": (ROOT / "src/discussion-stream.js").read_text(encoding="utf-8"),
        "loading": (ROOT / "src/loading.js").read_text(encoding="utf-8"),
        "growth-presentation": (ROOT.parents[1] / "services/forum-plugin/user-center-pulse/growth-presentation.js").read_text(encoding="utf-8"),
        "growth": (ROOT / "src/growth.js").read_text(encoding="utf-8"),
        "chat": (ROOT / "src/chat.js").read_text(encoding="utf-8"),
        "lobby": (ROOT / "src/lobby.js").read_text(encoding="utf-8"),
        "member-pages": (ROOT / "src/member-pages.js").read_text(encoding="utf-8"),
        "drafts-store": (ROOT.parents[1] / "services/forum-plugin/user-center-pulse/drafts-store.js").read_text(encoding="utf-8"),
        "personal-workspace": (ROOT / "src/personal-workspace.js").read_text(encoding="utf-8"),
        "assistant-binding": (ROOT / "src/assistant-binding.js").read_text(encoding="utf-8"),
        "tag-shortcuts": (ROOT / "src/tag-shortcuts.js").read_text(encoding="utf-8"),
        "search-suggestions": (ROOT.parents[1] / "services/forum-plugin/user-center-pulse/search-suggestions.js").read_text(encoding="utf-8"),
        "app": (ROOT / "src/app.js").read_text(encoding="utf-8"),
        "pulse-feed": (ROOT / "src/pulse-feed.js").read_text(encoding="utf-8"),
        "pulse-core": (ROOT / "src/pulse-core.js").read_text(encoding="utf-8"),
    }
    for name in ('community-greeting', 'newyear-red-packet', 'intents', 'home-v2', 'search-v2', 'knowledge-v2', 'creators', 'showcase', 'spotlight', 'connect', 'connect-market', 'connect-assistant'):
        sources[name] = (ROOT / 'src' / (name + '.js')).read_text(encoding='utf-8')
    # Keep one lazy studio entry. Attach the non-privileged achievement view
    # before the profile module dispatches its ready event.
    sources['creators'] = '\n;\n'.join((sources.pop('showcase'), sources.pop('spotlight'), sources['creators']))
    # Legal pages have one source: the public SEO body is also the in-app page.
    seo_pages = json.loads((ROOT / "src/seo-pages.json").read_text(encoding="utf-8"))
    legal = {route: {"title": seo_pages[route]["title"].split("｜")[0], "body": seo_pages[route]["body"]} for route in ("/tos", "/privacy")}
    sources["legal"] = "'use strict';\nwindow.MetarLegal = Object.freeze(" + json.dumps(legal, ensure_ascii=False, separators=(",", ":")) + ");\n"
    # Keep the supplied artwork intact. Embedding it makes the SVG icon
    # self-contained: SVGs loaded as images cannot fetch external image URLs.
    brand = (ROOT / "src/images/brand-logo.jpg").read_bytes()
    sources["favicon"] = ('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 1024">'
                          '<image width="1024" height="1024" href="data:image/jpeg;base64,'
                          + base64.b64encode(brand).decode("ascii") + '"/></svg>\n')
    icon_name, icons = favicon_assets()
    # Reuse the Answer guard as a same-origin ES module for the shell and blog.
    guard = ROOT.parents[1] / 'services/forum-plugin/user-center-pulse/native-favicon.js'
    sources['native-favicon'] = guard.read_text(encoding='utf-8') + '\ninstallNativeFavicon();\n'
    if f"'/metar-assets/{icon_name}'" not in sources['native-favicon']:
        raise ValueError('stale native favicon: run export-brand.cjs --favicon-only')
    production_text = "\n".join(sources.values())
    for marker in BANNED_PRODUCTION_MARKERS:
        if marker.lower() in production_text.lower():
            raise ValueError(f"production source contains banned marker: {marker}")

    if output.exists():
        shutil.rmtree(output)
    assets = output / "assets"
    assets.mkdir(parents=True)

    base_css = (PROTOTYPE_ROOT / "src/styles.css").read_text(encoding="utf-8")
    production_css = (ROOT / "src/styles.css").read_text(encoding="utf-8")
    production_css += "\n" + (ROOT / "src/lobby.css").read_text(encoding="utf-8")
    production_css += "\n" + (ROOT / "src/home-v2.css").read_text(encoding="utf-8")
    back_button_css = (ROOT.parents[1] / "services/forum-plugin/user-center-pulse/back-button.css").read_text(encoding="utf-8")
    tokens = (PROTOTYPE_ROOT / "shared/theme-tokens.css").read_text(encoding="utf-8")
    (assets / "app.css").write_text(f"{base_css}\n{tokens}\n{production_css}\n{back_button_css}\n", encoding="utf-8")
    (assets / "seo.js").write_text(sources["seo"], encoding="utf-8")
    (assets / "i18n.js").write_text(sources["i18n"], encoding="utf-8")
    (assets / "adapters.js").write_text(sources["adapters"], encoding="utf-8")
    (assets / "taxonomy.js").write_text(sources["taxonomy"], encoding="utf-8")
    (assets / "marketplace.js").write_text(sources["marketplace"], encoding="utf-8")
    (assets / "models.js").write_text(sources["models"], encoding="utf-8")
    (assets / "award-honors.js").write_text(sources["award-honors"], encoding="utf-8")
    (assets / "awards.js").write_text(sources["awards"], encoding="utf-8")
    (assets / "home-ads.js").write_text(sources["home-ads"], encoding="utf-8")
    (assets / "admin-publishing.js").write_text(sources["admin-publishing"], encoding="utf-8")
    (assets / "admin-models.js").write_text(sources["admin-models"], encoding="utf-8")
    (assets / "tools.js").write_text(sources["tools"], encoding="utf-8")
    (assets / "legal.js").write_text(sources["legal"], encoding="utf-8")
    (assets / "avatars.js").write_text(sources["avatars"], encoding="utf-8")
    (assets / "admin-periods.js").write_text(sources["admin-periods"], encoding="utf-8")
    (assets / "admin-pulse.js").write_text(sources["admin-pulse"], encoding="utf-8")
    (assets / "return-navigation.js").write_text(sources["return-navigation"], encoding="utf-8")
    (assets / "router.js").write_text(sources["router"], encoding="utf-8")
    (assets / "route-policy.js").write_text(sources["route-policy"], encoding="utf-8")
    (assets / "theme.js").write_text(sources["theme"], encoding="utf-8")
    (assets / "sidebar.js").write_text(sources["sidebar"], encoding="utf-8")
    (assets / "discussion-stream.js").write_text(sources["discussion-stream"], encoding="utf-8")
    (assets / "loading.js").write_text(sources["loading"], encoding="utf-8")
    (assets / "growth-presentation.js").write_text(sources["growth-presentation"], encoding="utf-8")
    (assets / "growth.js").write_text(sources["growth"], encoding="utf-8")
    (assets / "chat.js").write_text(sources["chat"], encoding="utf-8")
    shutil.copyfile(ROOT / 'src/notices.js', assets / 'notices.js')
    (assets / "lobby.js").write_text(sources["lobby"], encoding="utf-8")
    shutil.copyfile(ROOT / "src/limited-gifts.js", assets / "limited-gifts.js")
    (assets / "member-pages.js").write_text(sources["member-pages"], encoding="utf-8")
    (assets / "drafts-store.js").write_text(sources["drafts-store"], encoding="utf-8")
    (assets / "personal-workspace.js").write_text(sources["personal-workspace"], encoding="utf-8")
    (assets / "assistant-binding.js").write_text(sources["assistant-binding"], encoding="utf-8")
    shutil.copyfile(ROOT / "src/personal-workspace.css", assets / "personal-workspace.css")
    (assets / "tag-shortcuts.js").write_text(sources["tag-shortcuts"], encoding="utf-8")
    (assets / "search-suggestions.js").write_text(sources["search-suggestions"], encoding="utf-8")
    for name in ('community-greeting', 'newyear-red-packet', 'intents', 'home-v2', 'search-v2', 'knowledge-v2', 'creators', 'connect', 'connect-market', 'connect-assistant'):
        (assets / (name + '.js')).write_text(sources[name], encoding='utf-8')
    for name in ('community-greeting', 'search-v2', 'knowledge-v2', 'marketplace-v2', 'connect', 'connect-market', 'connect-assistant'):
        shutil.copyfile(ROOT / 'src' / (name + '.css'), assets / (name + '.css'))
    studio_style = "\n".join((ROOT / 'src' / (module + '.css')).read_text(encoding='utf-8')
                             for module in ('creators', 'showcase', 'spotlight'))
    (assets / 'creators.css').write_text(studio_style, encoding='utf-8')
    (assets / "pulse-feed.js").write_text(sources["pulse-feed"], encoding="utf-8")
    (assets / "pulse-core.js").write_text(sources["pulse-core"], encoding="utf-8")
    shutil.copyfile(ROOT / "src/pulse-core.css", assets / "pulse-core.css")
    shutil.copyfile(ROOT / "src/images/pulse-gift-hero.webp", assets / "pulse-gift-hero.webp")
    (assets / "favicon.svg").write_text(sources["favicon"], encoding="utf-8")
    for name in DOWNLOAD_IMAGES + GREETING_IMAGES:
        shutil.copyfile(ROOT / 'src/images' / name, assets / name)
    (assets / "brand-logo.jpg").write_bytes(brand)
    for name, data in icons.items():
        (assets / name).write_bytes(data)
    (assets / 'native-favicon.js').write_text(sources['native-favicon'], encoding='utf-8')
    (assets / "account-switch.js").write_text(sources["account-switch"], encoding="utf-8")
    (assets / "analytics-client.js").write_text(sources["analytics-client"], encoding="utf-8")
    (assets / "analytics.js").write_text(sources["analytics"], encoding="utf-8")
    # Fingerprint the exact files copied to the release. The shell loads page-
    # specific code/styles on demand; its own digest incorporates their versions.
    def fingerprint(path):
        return hashlib.sha256(path.read_bytes()).hexdigest()[:16]

    versions = {p.name: fingerprint(p) for p in sorted(assets.iterdir()) if p.suffix in ('.js', '.css')}
    marker = '/* BUILD_ASSET_VERSIONS */ {}'
    if sources['app'].count(marker) != 1:
        raise ValueError('missing asset version injection point')
    app = sources['app'].replace(marker, json.dumps(versions, separators=(',', ':')))
    (assets / 'app.js').write_text(app, encoding='utf-8')
    versions['app.js'] = fingerprint(assets / 'app.js')
    # A query change alone can reuse a stale tab/bookmark icon. Change the path.
    index = sources['index'].replace('__METAR_FAVICON__', icon_name)
    for name, digest in versions.items():
        index = index.replace('/metar-assets/' + name + '"', '/metar-assets/' + name + '?v=' + digest + '"')
    build_seo(output, index, config["siteName"])
    runtime = "window.__METAR_RUNTIME_CONFIG__ = Object.freeze(" + json.dumps(config, ensure_ascii=False, separators=(",", ":")) + ");\n"
    (output / "runtime-config.js").write_text(runtime, encoding="utf-8")
    (output / "BUILD_INFO.json").write_text(json.dumps({"kind": "production", "mockData": False, "config": config_path.name}, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    # These are public web assets. A private deployment umask must not make
    # them unreadable to nginx, which runs under a different UID.
    output.chmod(0o755)
    assets.chmod(0o755)
    for path in output.rglob("*"):
        path.chmod(0o755 if path.is_dir() else 0o644)
    if verify:
        verify_build(output)
    print(f"Built production METAR frontend: {output}")


if __name__ == "__main__":
    args = parse_args()
    build(args.output.resolve(), args.config.resolve(), args.verify)
