"""Create one local-only design review file. Production uses a different build."""
import base64
import json
from pathlib import Path
import re
from xml.etree import ElementTree

ROOT = Path(__file__).resolve().parent
ART = ['folds', 'desk', 'press'] + [f'face{i}' for i in range(6)]


def embedded_art(name):
    # Normalize checkout line endings before encoding the inline SVGs.
    raw = (ROOT / 'art' / (name + '.svg')).read_text(encoding='utf-8').encode('utf-8')
    svg = ElementTree.fromstring(raw)
    if svg.tag.split('}')[-1] != 'svg' or not svg.get('viewBox'):
        raise ValueError(f'{name}: SVG with viewBox required')
    for node in svg.iter():
        if node.tag.split('}')[-1] in {'script', 'image', 'foreignObject', 'animate', 'set'}:
            raise ValueError(f'{name}: expected static vector artwork')
        for attr, val in node.attrib.items():
            attr = attr.split('}')[-1].lower()
            if attr.startswith('on') or (attr in {'href', 'src'} and not val.startswith('#')):
                raise ValueError(f'{name}: active or remote resource')
    if re.search(rb'@import|url\(\s*[\'"]?[^#\s\'"]', raw, re.I):
        raise ValueError(f'{name}: external style reference')
    return 'data:image/svg+xml;base64,' + base64.b64encode(raw).decode('ascii')


def build():
    page = (ROOT / 'index.html').read_text(encoding='utf-8')
    css = (ROOT / 'studio.css').read_text(encoding='utf-8')
    page = page.replace('<link rel="stylesheet" href="studio.css" />', f'<style>{css}</style>')
    images = {name: embedded_art(name) for name in ART}
    for name in ['artwork', 'studio']:
        source = (ROOT / f'{name}.js').read_text(encoding='utf-8')
        if name == 'artwork':
            source = source.replace('/* embedded-art */ {}', json.dumps(images))
        if '</script' in source.lower():
            raise ValueError('unexpected closing script tag')
        page = page.replace(f'<script src="{name}.js"></script>', f'<script>{source}</script>')
    if (page.count('data:image/svg+xml;base64,') != len(ART)
            or '<script src=' in page or '<link rel="stylesheet"' in page
            or '<style>' not in page):
        raise ValueError('incomplete standalone preview')
    out = ROOT / 'dist' / 'METAR-Studio.html'
    out.parent.mkdir(exist_ok=True)
    out.write_bytes(page.encode('utf-8'))
    print(f'{out.name} ({out.stat().st_size:,} bytes; {len(ART)} illustrations)')


if __name__ == '__main__':
    build()
