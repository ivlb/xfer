"""Capture the final caption/layout and both sides of mobile configuration diagrams."""
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys

page = sys.argv[1]
orca = os.environ.get('ORCA_CLI_COMMAND', 'orca')
destination = Path(__file__).resolve().parents[3] / 'apps/web/evidence'


def browser(command, *args):
    result = json.loads(subprocess.check_output([orca, command, '--page', page, *args, '--json'], text=True))
    assert result['ok'], result
    return result['result']


def evaluate(expression):
    return json.loads(browser('eval', '--expression', f'JSON.stringify({expression})')['result'])


origin = evaluate('location.origin')
assert origin == 'http://127.0.0.1:4174'
for width, height in [(1440, 900), (390, 844)]:
    for language in ['zh', 'en']:
        evaluate(f'(localStorage.setItem("xfer-locale",{json.dumps(language)}),true)')
        browser('goto', '--url', origin)
        browser('viewport', '--width', str(width), '--height', str(height), *(['--mobile'] if width == 390 else []))
        evaluate('(document.documentElement.style.scrollBehavior="auto",true)')
        state = evaluate('({lang:document.documentElement.lang,width:document.documentElement.scrollWidth,captions:[...document.querySelectorAll("figcaption")].map(n=>n.textContent),install:document.getElementById("source-install").textContent})')
        assert state['lang'] == ('en' if language == 'en' else 'zh-CN') and state['width'] <= width, state
        assert state['install'] == f'curl -fsSL {origin}/install.sh | sh'
        assert all(('swipe horizontally' if language == 'en' else '左右滑动') in value for value in state['captions'])
        if language == 'en':
            missing = evaluate('(()=>{const w=document.createTreeWalker(document.body,NodeFilter.SHOW_TEXT),a=[];for(let n=w.nextNode();n;n=w.nextNode())if(!n.parentElement.closest(".locale-toggle,script,style")&&/[\u3400-\u9fff]/.test(n.textContent))a.push(n.textContent);return a})()')
            assert missing == [], missing
        prefix = f'first-use-20261210-local2-{state["lang"]}-{width}px'

        def save(suffix):
            source = browser('screenshot')['path']
            shutil.copyfile(source, destination / f'{prefix}{suffix}.png')

        save('')
        for anchor in ['install', 'configure', 'transfer']:
            evaluate(f'(document.getElementById({json.dumps(anchor)}).scrollIntoView(),true)')
            save('-' + anchor)
        evaluate('([...document.querySelectorAll("details")].forEach(n=>n.open=true),true)')
        for diagram in ['harbor', 'zot']:
            selector = f'img[src="/guides/{diagram}-webhook.svg"]'
            evaluate(f'(document.querySelector({json.dumps(selector)}).scrollIntoView(),true)')
            save('-' + diagram)
            assert evaluate(f'document.querySelector({json.dumps(selector)}).complete && document.querySelector({json.dumps(selector)}).naturalWidth===760')
            if width == 390:
                offset = evaluate(f'(()=>{{const p=document.querySelector({json.dumps(selector)}).closest("figure");p.scrollLeft=p.scrollWidth-p.clientWidth;return p.scrollLeft}})()')
                assert offset > 0
                save('-' + diagram + '-right')
        print(f'PASS final {state["lang"]} {width}px: captions, locale, no document overflow, installer and source/Sync diagram screenshots', flush=True)
