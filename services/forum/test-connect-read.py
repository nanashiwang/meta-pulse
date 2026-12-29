#!/usr/bin/env python3
"""Offline regression against the cached Answer release and the Dockerfile patch order."""
import os
from pathlib import Path
import re
import shutil
import stat
import subprocess
import sys
import tempfile


FORUM = Path(__file__).resolve().parent
PATCH = 'answer-connect-read.patch'


def run(*args, **kwargs):
    result = subprocess.run(args, capture_output=True, creationflags=getattr(subprocess, 'CREATE_NO_WINDOW', 0), **kwargs)
    if result.stderr:
        print(result.stderr.decode(errors='replace'), file=sys.stderr, end='', flush=True)
    output = result.stdout.decode(errors='replace')
    if output and args[:2] != ('go', 'env'):
        print(output, end='', flush=True)
    result.check_returncode()
    return output


def main():
    os.environ.update(GOWORK='off', GOPROXY='off', GOTOOLCHAIN='local', CGO_ENABLED='0')
    cache = Path(run('go', 'env', 'GOMODCACHE', cwd=FORUM).strip())
    source = cache / 'github.com/apache/answer@v1.7.1'
    if not source.is_dir():
        raise SystemExit('Answer v1.7.1 must already be in the local Go module cache')
    docker = (FORUM / 'Dockerfile').read_text(encoding='utf-8')
    patches = re.findall(r'patch -p1 --fuzz=0 < /build/(answer-[\w-]+\.patch)', docker)
    if patches.count(PATCH) != 1 or f'source=services/forum/{PATCH},target=/build/{PATCH}' not in docker:
        raise SystemExit('Missing or duplicated Connect read patch in forum build')
    temp = Path(tempfile.gettempdir()).resolve()
    with tempfile.TemporaryDirectory(prefix='metar-connect-read-', dir=temp) as path:
        root = Path(path).resolve()
        if root.parent != temp or not root.name.startswith('metar-connect-read-'):
            raise SystemExit('Unexpected test build directory')
        work = root / 'answer'
        shutil.copytree(source, work)
        for item in work.rglob('*'):
            item.chmod(item.stat().st_mode | stat.S_IWUSR)
        shutil.copyfile(FORUM / 'editor-formatting.mjs', work / 'ui/src/components/Editor/utils/formatting.js')
        run(sys.executable, FORUM / 'normalize-source.py', work)
        for patch in patches:
            run('patch', '-s', '--batch', '--forward', '-p1', '--fuzz=0', cwd=work,
                input=(FORUM / patch).read_bytes().replace(b'\r\n', b'\n'))
        print(f'Applied {len(patches)} Answer patches in image order', flush=True)
        log = run('go', 'test', '-mod=readonly', './internal/controller', '-run', '^TestMetarConnectRead',
                  '-count=1', '-v', '-timeout=60s', cwd=work, env=dict(os.environ, GIN_MODE='release'))
        for name in ('Boundary', 'Views'):
            if f'--- PASS: TestMetarConnectRead{name} ' not in log:
                raise SystemExit(f'Connect read test did not run: {name}')
    run('go', 'test', '-mod=readonly', '-count=1', './internal/catalog', cwd=FORUM.parent / 'connect')


if __name__ == '__main__':
    main()
