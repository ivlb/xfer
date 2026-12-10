"""Use Orca's real browser and system clipboard for bilingual disclosure checks."""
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

def evaluate(expression):
    return json.loads(browser('eval', '--expression', f'JSON.stringify({expression})')['result'])

def capture(name, selector):
    evaluate(f'(document.querySelector({json.dumps(selector)}).scrollIntoView({{block:"start",behavior:"instant"}}),true)')
    result = browser('screenshot')
    shutil.copyfile(result['path'], out / (name + '.png'))

def copy(id, expected):
    browser('focus', '--selector', f'button[commandfor="{id}"]')
    browser('keypress', '--key', 'Enter')
    assert subprocess.check_output(['pbpaste']).decode() == expected

for width in (1440, 390):
    for lang in ('zh', 'en'):
        evaluate(f'(localStorage.setItem("xfer-locale", "{lang}"),true)')
        browser('goto', '--url', 'http://127.0.0.1:4174/#sync')
        browser('reload')
        browser('viewport', '--width', str(width), '--height', '900' if width == 1440 else '844', *(['--mobile'] if width == 390 else []))
        state = evaluate('({lang:document.documentElement.lang,closed:!document.querySelector("#sync-local").open,kodoClosed:!document.querySelector("#relay-upload").closest("details").open,width:document.documentElement.scrollWidth,client:document.documentElement.clientWidth,pull:document.querySelector("#sync-pull").textContent,hint:document.querySelector("#sync-local").parentElement.querySelector("p").textContent,upload:document.querySelector("#relay-upload").textContent,download:document.querySelector("#relay-download").textContent,version:document.querySelector("#install > .note:last-child").textContent})')
        assert state['lang'] == ('zh-CN' if lang == 'zh' else 'en'), state
        assert state['closed'] and state['kodoClosed'] and state['width'] <= state['client'] <= width, state
        assert state['pull'] == 'docker pull hub.vlb.cn/public/xfer-sync:REPLACE_WITH_PUBLISHED_VERSION', state
        assert state['upload'] == 'xfer upload ./hello.txt' and state['download'] == 'xfer download ./received', state
        assert 'REPLACE_WITH_PUBLISHED_VERSION' in state['hint'] and ('不可直接拉取' in state['hint'] if lang == 'zh' else 'cannot be pulled' in state['hint']), state
        assert '0.1.0-local.20261211.1' in state['version'], state
        capture(f'sync-{lang}-{width}-default', '#sync > .steps > li')
        copy('sync-pull', state['pull'])
        # Native summary Enter toggle, not a synthetic DOM click.
        browser('focus', '--selector', '#sync-local > summary')
        browser('keypress', '--key', 'Enter')
        assert evaluate('document.querySelector("#sync-local").open')
        capture(f'sync-{lang}-{width}-expanded', '#sync-local')
        archive = evaluate('document.querySelector("#sync-build").textContent')
        assert 'curl -fsSLO http://127.0.0.1:4174/releases/xfer-sync/1.3.2-local.20261210.1/' in archive and 'docker load' in archive
        copy('sync-build', archive)
        # Check scrollable code can be navigated by keyboard on small screens.
        browser('focus', '--selector', 'pre:has(> #sync-build)')
        if width == 390:
            evaluate('(document.querySelector("#sync-build").parentElement.scrollLeft=0,true)')
            browser('focus', '--selector', 'pre:has(> #sync-build)')
            browser('keypress', '--key', 'ArrowRight')
            assert evaluate('document.querySelector("#sync-build").parentElement.scrollLeft > 0')
        capture(f'kodo-{lang}-{width}-default', '#transfer')
        browser('focus', '--selector', '#transfer > details:not([open]) > summary')
        browser('keypress', '--key', 'Enter')
        assert evaluate('document.querySelector("#relay-upload").closest("details").open')
        copy('relay-upload', state['upload'])
        copy('relay-download', state['download'])
        capture(f'kodo-{lang}-{width}-expanded', '#transfer > details:last-of-type')
        assert evaluate('document.documentElement.scrollWidth <= document.documentElement.clientWidth')
        note = evaluate('document.querySelector("#relay-upload").closest("details").querySelector(".note").textContent')
        assert './received/hello.txt' in note and ('本地目的目录' in note if lang == 'zh' else 'local destination directory' in note)
        print(f'PASS {lang} {width}px: default/expanded Sync and Kodo, tag risk, exact clipboard x4, keyboard details, no document overflow; {state}', flush=True)
console = browser('console', '--limit', '100')
assert not console['truncated'] and not any(item.get('level') == 'error' for item in console['entries']), console
print('PASS browser console: no errors')
