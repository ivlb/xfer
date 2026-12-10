"""Focused real-browser check; public pull is parsed with a stub, never executed."""
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import urllib.request

page = sys.argv[1]
orca = os.environ.get('ORCA_CLI_COMMAND', '/Applications/Orca.app/Contents/Resources/bin/orca')
out = Path(__file__).resolve().parent
origin = 'http://127.0.0.1:4174'
expected = 'VERSION=REPLACE_WITH_PUBLISHED_VERSION\ndocker pull "hub.vlb.cn/public/xfer-sync:${VERSION}"'
before = json.loads(json.loads((out / 'blocks-before.json').read_text())['result']['result'])


def browser(command, *args):
    response = json.loads(subprocess.check_output([orca, command, '--page', page, *args, '--json'], text=True))
    assert response.get('ok'), response
    return response['result']


def evaluate(expression):
    return json.loads(browser('eval', '--expression', f'JSON.stringify({expression})')['result'])


def capture(name, expression):
    evaluate(expression)
    screenshot = browser('screenshot')
    shutil.copyfile(screenshot['path'], out / name)


results = []
for width in (1440, 390):
    for language in ('zh', 'en'):
        evaluate(f'(localStorage.setItem("xfer-locale", "{language}"),true)')
        browser('reload')
        browser('wait', '--load', 'load')
        browser('wait', '--selector', '#sync-pull')
        browser('viewport', '--width', str(width), '--height', '900' if width == 1440 else '844', *(['--mobile'] if width == 390 else []))
        state = evaluate('({lang:document.documentElement.lang,width:document.documentElement.scrollWidth,client:document.documentElement.clientWidth,text:document.querySelector("#sync .steps > li").innerText,blocks:Object.fromEntries([...document.querySelectorAll("#sync code[id]")].map(n=>[n.id,n.textContent])),children:document.querySelector("#sync-pull").children.length,pre:document.querySelector("#sync-pull").parentElement.outerHTML})')
        assert state['lang'] == ('zh-CN' if language == 'zh' else 'en'), state
        assert state['width'] <= state['client'] <= width, state
        assert state['blocks']['sync-pull'] == expected and state['children'] == 0, state
        assert all(state['blocks'][key] == value for key, value in before.items()), 'Existing local command/config changed'
        assert 'tabindex="0"' in state['pre'] and 'role="region"' in state['pre']
        labels = ('已发布镜像：', '当前本地预览：', '尚未证实', '发布方确认') if language == 'zh' else ('Published image:', 'Current local preview:', 'unconfirmed', 'publisher-confirmed')
        assert all(text in state['text'] for text in labels), state
        if language == 'en':
            assert not any('\u4e00' <= char <= '\u9fff' for char in state['text']), state
        for key in ('sync-pull', 'sync-build'):
            selector = f'button[commandfor="{key}"]'
            evaluate(f'(document.querySelector({json.dumps(selector)}).scrollIntoView({{block:"center",behavior:"instant"}}),true)')
            subprocess.run(['pbcopy'], input=b'xfer-copy-check-sentinel', check=True)
            browser('focus', '--selector', selector)
            browser('click', '--selector', selector)
            browser('wait', '--selector', selector + ' + .copy-status:not(:empty)')
            actual = subprocess.check_output(['pbpaste']).decode()
            assert actual == state['blocks'][key], {'language': language, 'width': width, 'key': key, 'clipboard': actual}
        capture(f'public-{language}-{width}.png', '(document.querySelector("#sync .steps > li").scrollIntoView({block:"start",behavior:"instant"}),true)')
        capture(f'local-{language}-{width}.png', '(document.querySelector("#sync-build").closest(".snippet").previousElementSibling.scrollIntoView({block:"start",behavior:"instant"}),true)')
        if width == 390:
            evaluate('(document.querySelector("#sync-pull").closest(".snippet").scrollIntoView({block:"center",behavior:"instant"}),true)')
            # Focus the existing scrollable region and use trusted keyboard input.
            browser('focus', '--selector', 'pre[aria-label="' + ('公开镜像地址 · 先替换 VERSION' if language == 'zh' else 'Public image address · replace VERSION first') + '"]')
            browser('keypress', '--key', 'ArrowRight')
            assert evaluate('document.querySelector("#sync-pull").parentElement.scrollLeft') > 0
            capture(f'public-right-{language}-{width}.png', '(document.querySelector("#sync-pull").parentElement.scrollLeft=10000,true)')
        results.append({'language': language, 'width': width, 'clipboard': ['sync-pull', 'sync-build'], 'text': state['text'], 'public_command': state['blocks']['sync-pull']})
        print(f'PASS {language} {width}px: two paths, visible literal VERSION placeholder, actual public/local clipboard, unchanged local snippets/config, no page overflow', flush=True)

with tempfile.TemporaryDirectory(prefix='xfer-sync-pull-parse-') as directory:
    root = Path(directory)
    stub = root / 'docker'
    stub.write_text('#!/bin/sh\nprintf "%s\\n" "$@"\n')
    stub.chmod(0o700)
    result = subprocess.check_output(['sh', '-ec', expected], cwd=root, env={**os.environ, 'PATH': directory + os.pathsep + os.environ['PATH']}, text=True)
    assert result == 'pull\nhub.vlb.cn/public/xfer-sync:REPLACE_WITH_PUBLISHED_VERSION\n', result
    assert list(root.iterdir()) == [stub], 'Unexpected shell redirection output'
print('PASS copied public command passes a literal image argument to a Docker stub; no redirect and no public pull attempted', flush=True)

archive = origin + '/releases/xfer-sync/1.3.2-local.20261210.1/xfer-sync-linux-amd64.tar.gz'
with urllib.request.urlopen(archive) as response:
    digest = hashlib.file_digest(response, 'sha256').hexdigest()
with urllib.request.urlopen(archive + '.sha256') as response:
    assert digest == response.read().decode().split()[0]
print('PASS unchanged local archive downloads over HTTP and matches SHA256: ' + digest, flush=True)
console = browser('console', '--limit', '100')
assert not console['truncated'] and not any(item.get('level') == 'error' for item in console['entries']), console
print('PASS browser console: no errors', flush=True)
(out / 'browser-results.json').write_text(json.dumps(results, ensure_ascii=False, indent=2))
