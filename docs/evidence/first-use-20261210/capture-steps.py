import json
import os
from pathlib import Path
import shutil
import subprocess
import sys

page = sys.argv[1]
orca = os.environ.get('ORCA_CLI_COMMAND', 'orca')
def browser(command, *args):
    p = subprocess.run([orca, command, '--page', page, *args, '--json'], capture_output=True, text=True, check=True)
    response = json.loads(p.stdout)
    assert response['ok'], response
    return response['result']
def evaluate(expression):
    return json.loads(browser('eval', '--expression', f'JSON.stringify({expression})')['result'])
for width, height in [(1440, 900), (390, 844)]:
    for lang in ['zh-CN', 'en']:
        browser('goto', '--url', 'http://127.0.0.1:4174/')
        browser('viewport', '--width', str(width), '--height', str(height), *(['--mobile'] if width == 390 else []))
        if evaluate('document.documentElement.lang') != lang:
            browser('click', '--selector', '.locale-toggle')
        evaluate('(document.documentElement.style.scrollBehavior="auto")')
        for anchor in ['install', 'configure', 'transfer']:
            browser('focus', '--selector', f'#relay .flow a[href="#{anchor}"]')
            browser('keypress', '--key', 'Enter')
            state = evaluate(f'({{hash:location.hash,y:document.getElementById("{anchor}").getBoundingClientRect().top,width:document.documentElement.scrollWidth,client:document.documentElement.clientWidth}})')
            assert state['hash'] == '#' + anchor and abs(state['y'] - 24) < 2, state
            assert state['width'] == state['client'] == width, state
            capture = browser('screenshot')
            destination = Path('apps/web/evidence') / f'first-use-20261210-{lang}-{width}px-{anchor}.png'
            shutil.copyfile(capture['path'], destination)
            print(f'PASS trusted keyboard activation, target geometry, no overflow and screenshot: {lang} {width}px {anchor} {state}', flush=True)
