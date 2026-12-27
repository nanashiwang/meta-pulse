#!/usr/bin/env python3
"""Apply the real image patch stack to a writable temporary module and test it."""
import os
from pathlib import Path
import re
import shutil
import stat
import subprocess
import sys
import tempfile


FORUM = Path(__file__).resolve().parent
MODULE = 'github.com/apache/answer@v1.7.1'


def main():
    os.environ['GOWORK'] = 'off'
    source = Path(subprocess.check_output(['go', 'env', 'GOMODCACHE'], text=True).strip()) / MODULE
    if not source.is_dir():
        subprocess.run(['go', 'mod', 'download', MODULE], check=True)
    patches = re.findall(r'patch -p1 --fuzz=0 < /build/(answer-[\w-]+\.patch)',
                         (FORUM / 'Dockerfile').read_text(encoding='utf-8'))
    if (patches.count('answer-intents.patch') != 1 or
            patches.index('answer-intents.patch') < 21 or
            patches.index('answer-announcement-pin.patch') > patches.index('answer-intents.patch')):
        raise SystemExit('Missing or misplaced Answer intent patch')
    patch = shutil.which('patch')
    if not patch:
        raise SystemExit('GNU patch is required; run under Bash with patch on PATH')
    with tempfile.TemporaryDirectory(prefix='answer-intents-') as directory:
        work = Path(directory) / 'answer'
        shutil.copytree(source, work)
        for path in [work, *work.rglob('*')]:
            path.chmod(path.stat().st_mode | stat.S_IWUSR)
        shutil.copyfile(FORUM / 'editor-formatting.mjs', work / 'ui/src/components/Editor/utils/formatting.js')
        subprocess.run([sys.executable, FORUM / 'normalize-source.py', work], check=True)
        for name in patches:
            subprocess.run([patch, '-s', '--batch', '--forward', '-p1', '--fuzz=0'], check=True,
                           cwd=work, input=(FORUM / name).read_bytes().replace(b'\r\n', b'\n'))
        print(f'Applied {len(patches)} Answer patches in image order', flush=True)
        subprocess.run(['go', 'test', '-mod=readonly', './internal/migrations', './internal/schema',
                        './internal/service/content', './internal/service/question_common',
                        './internal/repo/question', './internal/repo/answer', './internal/repo/notification',
                        './internal/service/notification', './internal/controller',
                        '-run', '^TestMetar(Intent|AIContent|Announcement|Linked|CommentPreview|QuestionParticipants)', '-count=1', '-timeout=90s'],
                       cwd=work, check=True)
        print('Native Answer intent, discussion, notification, announcement and disclosure tests passed', flush=True)
        if os.environ.get('METAR_INTENTS_BROWSER') == '1':
            subprocess.run(['node', FORUM / 'test-intents.cjs', work], check=True)
            print('Offline browser checks passed', flush=True)


if __name__ == '__main__':
    main()
