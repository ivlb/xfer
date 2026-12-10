"""Capture the entire expanded Kodo disclosure, including its heading."""
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys

page = sys.argv[1]
orca = os.environ.get('ORCA_CLI_COMMAND', '/Applications/Orca.app/Contents/Resources/bin/orca')
out = Path(__file__).resolve().parent
def browser(command, *args):
    p = subprocess.run([orca, command, '--page', page, *args, '--json'], capture_output=True, text=True, timeout=40)
    response = json.loads(p.stdout)
    assert response['ok'], response
    return response['result']
for width in (1440, 390):
    for lang in ('zh', 'en'):
        browser('eval', '--expression', f'localStorage.setItem("xfer-locale", "{lang}")')
        browser('reload')
        browser('viewport', '--width', str(width), '--height', '900' if width == 1440 else '844', *(['--mobile'] if width == 390 else []))
        browser('eval', '--expression', 'document.querySelector("#transfer > details:last-of-type").scrollIntoView({block:"start",behavior:"instant"})')
        browser('focus', '--selector', '#transfer > details:last-of-type > summary')
        browser('keypress', '--key', 'Enter')
        browser('eval', '--expression', 'document.querySelector("#transfer > details:last-of-type").scrollIntoView({block:"start",behavior:"instant"})')
        result = browser('screenshot')
        shutil.copyfile(result['path'], out / f'kodo-{lang}-{width}-expanded.png')
        print(f'Captured Kodo {lang} {width}px including summary, both exact commands and local destination explanation', flush=True)
