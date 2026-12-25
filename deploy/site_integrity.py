"""Refuse to replace locally extended services with incomplete builds.

Read the resolved Compose model only from stdin. Never print the model, Docker
diagnostics, mount paths, image names, marker lists or build inputs.
"""
import hashlib
import json
from pathlib import Path
import re
import subprocess
import sys


COMPONENTS = ('forum', 'pulse-api')
PATCH = 'org.metar.site-patch.sha256'
REVISION = 'org.opencontainers.image.revision'


class Incomplete(Exception):
    pass


def docker(*args):
    return subprocess.check_output(['docker', *args], text=True, stderr=subprocess.DEVNULL, timeout=30)


def containers(project):
    # Include stopped containers and orphans: removing an overlay can remove the
    # gateway from the new Compose model without removing its previous mounts.
    fmt = '{{.ID}}\t{{.Label "com.docker.compose.service"}}\t{{.Label "com.docker.compose.oneoff"}}'
    rows = docker('ps', '-a', '--filter', 'label=com.docker.compose.project='+project, '--format', fmt)
    for line in rows.splitlines():
        cid, service, oneoff = line.split('\t')
        if oneoff.lower() == 'true' or service not in (*COMPONENTS, 'gateway'):
            continue
        fmt = ''.join('{{with index .Config.Labels "'+key+'"}}{{.}}{{end}}\t' for key in (PATCH, REVISION))
        digest, revision, mounts = docker('inspect', '--format', fmt+'{{json .Mounts}}', cid).split('\t', 2)
        yield service, digest, revision, json.loads(mounts)


def check_mounts(model, service, mounts, installed):
    spec = model['services'].get(service)
    if spec is None:
        raise Incomplete('previous service missing')
    targets = {v['target']: v for v in spec.get('volumes', [])}
    if installed:
        required = {path for path, v in targets.items() if v['type'] == 'bind' or (service == 'forum' and path == '/data')}
        if not required.issubset({m['Destination'] for m in mounts}):
            raise Incomplete('required mount not installed')
    for old in mounts:
        target, kind = old['Destination'], old['Type']
        if kind != 'bind' and not (service == 'forum' and target == '/data'):
            continue
        new = targets.get(target, {})
        if new.get('type') != kind or bool(new.get('read_only', False)) == old['RW']:
            raise Incomplete('mount missing or access changed')
        if kind == 'bind':
            src = Path(new['source'])
            if not src.samefile(old['Source']) or (src.is_file() and not src.stat().st_size):
                raise Incomplete('mount replaced or empty')
        elif model['volumes'][new['source']]['name'] != old['Name']:
            raise Incomplete('attachment volume changed')


def build_input(model, service):
    spec = model['services'][service]
    build = spec.get('build', {})
    pin = build.get('args', {}).get('SITE_PATCH_SHA256')
    sources = []
    for item in build.get('secrets', []):
        item = {'source': item} if isinstance(item, str) else item
        if item.get('target', item['source']) in ('site_patch', '/run/secrets/site_patch'):
            sources.append(item['source'])
    if not pin and not sources:
        return None
    if not re.fullmatch('[a-f0-9]{64}', pin or '') or len(sources) != 1:
        raise Incomplete('incomplete build inputs')
    source = Path(model['secrets'][sources[0]]['file'])
    if not source.is_file() or not source.stat().st_size or hashlib.sha256(source.read_bytes()).hexdigest() != pin:
        raise Incomplete('missing or changed build input')
    image = spec.get('image')
    if not image or spec.get('pull_policy') != 'never' or any(
            name != service and other.get('image', model['name']+'-'+name) == image
            for name, other in model['services'].items()):
        raise Incomplete('expected a dedicated local image with pulling disabled')
    return pin


def verify(model, phase, revision, skip_forum):
    pins = {name: build_input(model, name) for name in COMPONENTS}
    if skip_forum and pins['forum']:
        raise Incomplete('cannot skip a locally extended forum')
    seen = set()
    for name, previous, running_revision, mounts in containers(model['name']):
        check_mounts(model, name, mounts, phase == 'installed')
        if previous and not pins.get(name):
            raise Incomplete('existing site extension omitted')
        if phase == 'installed' and pins.get(name) and (previous != pins[name] or running_revision != revision):
            raise Incomplete('installed extension mismatch')
        seen.add(name)
    if phase == 'installed' and 'gateway' in model['services'] and 'gateway' not in seen:
        raise Incomplete('gateway missing after update')
    for name, pin in pins.items():
        if not pin:
            continue
        if phase == 'installed' and name not in seen:
            raise Incomplete('site component missing after update')
        if phase == 'candidate':
            fmt = '{{index .Config.Labels "'+PATCH+'"}} {{index .Config.Labels "'+REVISION+'"}}'
            labels = docker('image', 'inspect', '--format', fmt, model['services'][name]['image'])
            if labels.split() != [pin, revision]:
                raise Incomplete('candidate image missing the expected site extension or revision')


if __name__ == '__main__':
    try:
        phase, revision, skip = sys.argv[1:]
        if phase not in ('inputs', 'candidate', 'installed'):
            raise Incomplete('invalid phase')
        verify(json.load(sys.stdin), phase, revision, skip == '1')
    except Incomplete as err:
        sys.exit('Site integrity: '+str(err))
    except (OSError, subprocess.SubprocessError, ValueError, KeyError, TypeError, AttributeError):
        sys.exit('Site integrity: unable to validate local configuration or images')
