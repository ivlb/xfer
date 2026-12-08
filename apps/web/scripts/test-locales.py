#!/usr/bin/env python3
"""Exercise both locales through Orca and compare real macOS clipboard bytes."""
import json
import os
import subprocess
import sys

ORCA = os.environ.get('ORCA_CLI_COMMAND', 'orca')
page = sys.argv[1]


def browser(command, *args):
    result = subprocess.run([ORCA, command, '--page', page, *args, '--json'],
                            check=True, capture_output=True, text=True)
    response = json.loads(result.stdout)
    assert response['ok'], response
    return response['result']


def evaluate(expression):
    return json.loads(browser('eval', '--expression', f'JSON.stringify({expression})')['result'])


def activate(selector):
    browser('focus', '--selector', selector)
    if selector == '.locale-toggle':
        browser('keypress', '--key', 'Enter')
    else:
        browser('click', '--selector', selector)


origin = evaluate('location.origin')
assert origin.startswith(('http://localhost:', 'http://127.0.0.1:')), origin
browser('goto', '--url', origin)
baseline = evaluate('[...document.querySelectorAll("code[id]")].map(n=>[n.id,n.textContent])')
assert len(baseline) == 14, len(baseline)
for width, height in [(1440, 900), (390, 844)]:
    for language in ['zh-CN', 'en']:
        if evaluate('document.documentElement.lang') != language:
            activate('.locale-toggle')
        browser('reload')
        browser('viewport', '--width', str(width), '--height', str(height),
                *(['--mobile'] if width == 390 else []))
        evaluate('(document.documentElement.style.scrollBehavior="auto")')
        state = evaluate('({lang:document.documentElement.lang,title:document.title,description:document.querySelector("meta[name=description]").content,stored:localStorage.getItem("xfer-locale"),width:document.documentElement.scrollWidth,client:document.documentElement.clientWidth})')
        assert state['lang'] == language and state['stored'] == ('en' if language == 'en' else 'zh'), state
        assert state['width'] <= state['client'] <= width, state
        assert ('跨网络' in state['title']) == (language == 'zh-CN'), state
        assert ('用 Relay' in state['description']) == (language == 'zh-CN'), state
        assert baseline == evaluate('[...document.querySelectorAll("code[id]")].map(n=>[n.id,n.textContent])')
        if language == 'en':
            untranslated = evaluate('(()=>{const w=document.createTreeWalker(document.body,NodeFilter.SHOW_TEXT),missing=[];for(let n=w.nextNode();n;n=w.nextNode())if(!n.parentElement.closest(".locale-toggle,script,style")&&/[\\u3400-\\u9fff]/.test(n.textContent))missing.push(n.textContent);return missing})()')
            assert untranslated == [], untranslated
            assert evaluate('[...document.querySelectorAll("[aria-label]:not(.locale-toggle)")].filter(n=>/[\\u3400-\\u9fff]/.test(n.ariaLabel)).map(n=>n.ariaLabel)') == []
        for anchor in ['relay', 'sync', 'install']:
            activate(f'nav a[href="#{anchor}"]')
            assert evaluate('location.hash') == f'#{anchor}'
        for selector in ['.path[href="#relay"]', '.path[href="#sync"]']:
            activate(selector)
            assert evaluate('location.hash') == ('#relay' if 'relay' in selector else '#sync')
        evaluate('([...document.querySelectorAll("details")].forEach(n=>n.open=true),true)')
        for identifier, text in baseline:
            activate(f'button[commandfor="{identifier}"]')
            assert subprocess.check_output(['pbpaste']).decode() == text, (language, width, identifier)
            assert evaluate(f'document.querySelector("button[commandfor={identifier}]").nextElementSibling.textContent').strip() == ('Copied' if language == 'en' else '已复制')
        evaluate('(Object.defineProperty(navigator.clipboard,"writeText",{configurable:true,value:()=>Promise.reject(new Error("test clipboard refusal"))}),true)')
        activate('button[commandfor="source-install"]')
        assert evaluate('document.querySelector("button[commandfor=source-install]").nextElementSibling.textContent').strip() == ('Copy failed; select the content below manually' if language == 'en' else '复制失败，请手动选择下方内容')
        activate('.theme-toggle')
        label = evaluate('document.querySelector(".theme-toggle").ariaLabel')
        assert label == ('Switch to dark theme' if language == 'en' else '切换深色主题'), label
        activate('.locale-toggle')
        label = evaluate('document.querySelector(".theme-toggle").ariaLabel')
        assert label == ('切换深色主题' if language == 'en' else 'Switch to dark theme'), label
        activate('.locale-toggle')
        activate('.theme-toggle')
        browser('goto', '--url', origin)
        browser('viewport', '--width', str(width), '--height', str(height),
                *(['--mobile'] if width == 390 else []))
        capture = browser('screenshot')
        print(f'PASS {language} {width}px: metadata, refresh, both guides, 14 real clipboard copies, simulated clipboard refusal, theme labels, identical command bytes; screenshot={capture}', flush=True)
console = browser('console', '--limit', '100')
assert not console['truncated'] and not console['entries'], console
print('PASS browser console: no errors', flush=True)
