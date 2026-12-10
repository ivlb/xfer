"""Focused browser check for the new pinned Relay release; layout code is unchanged."""
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import time

page = sys.argv[1]
orca = os.environ.get('ORCA_CLI_COMMAND', '/Applications/Orca.app/Contents/Resources/bin/orca')
out = Path(__file__).resolve().parent


def browser(command, *args):
    for attempt in range(15):
        result = subprocess.run([orca, command, '--page', page, *args, '--json'], capture_output=True, text=True, timeout=30)
        response = json.loads(result.stdout)
        if response.get('ok'):
            return response['result']
        message = response.get('error', {}).get('message', '')
        if command in ('focus', 'click') and 'input was not sent' in message and attempt < 14:
            time.sleep(2)
            continue
        raise AssertionError(response)


def evaluate(expression):
    return json.loads(browser('eval', '--expression', f'JSON.stringify({expression})')['result'])


origin = 'http://127.0.0.1:4174'
expected = f'curl -fsSL {origin}/install.sh | sh'
for width in (1440, 390):
    for language in ('zh', 'en'):
        evaluate(f'(localStorage.setItem("xfer-locale", "{language}"),true)')
        browser('goto', '--url', origin + '/#install')
        browser('reload')
        browser('viewport', '--width', str(width), '--height', '900' if width == 1440 else '844', *(['--mobile'] if width == 390 else []))
        state = evaluate('({language:document.documentElement.lang,width:document.documentElement.scrollWidth,client:document.documentElement.clientWidth,install:document.querySelector("#source-install").textContent,links:[...document.querySelectorAll(".downloads a")].map(n=>n.href),version:document.querySelector("#install > .note:last-child").textContent})')
        assert state['language'] == ('zh-CN' if language == 'zh' else 'en'), state
        assert state['width'] <= state['client'] <= width and state['install'] == expected, state
        assert '0.1.0-local.20261210.3' in state['version'], state
        platforms = ['darwin-amd64', 'darwin-arm64', 'linux-amd64', 'linux-arm64']
        assert state['links'] == [f'{origin}/releases/0.1.0-local.20261210.3/xfer-{p}.tar.gz' for p in platforms], state
        button = 'button[commandfor="source-install"]'
        browser('focus', '--selector', button)
        browser('click', '--selector', button)
        assert subprocess.check_output(['pbpaste']).decode() == expected
        for index, url in enumerate(state['links'], 1):
            selector = f'.downloads a:nth-child({index})'
            browser('focus', '--selector', selector)
            result = browser('click', '--selector', selector)
            assert any(item['origin'] == origin and item['filename'].startswith(f'xfer-{platforms[index - 1]}') for item in result['effects']['downloads']), result
        browser('focus', '--selector', button)
        capture = browser('screenshot')
        destination = out / f'install-{language}-{width}.png'
        shutil.copyfile(capture['path'], destination)
        print(f'PASS {language} {width}px: pinned .3 label, four .3 download clicks, actual one-line clipboard, no document overflow; screenshot={destination}', flush=True)
console = browser('console', '--limit', '100')
assert not console['truncated'] and not any(item.get('level') == 'error' for item in console['entries']), console
print('PASS browser console: no errors', flush=True)
