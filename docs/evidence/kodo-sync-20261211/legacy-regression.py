"""Installed CLI image/list parser regression with auditable tool substitutes."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile

binary = sys.argv[1]
with tempfile.TemporaryDirectory(prefix='xfer-legacy-') as temp:
    root = Path(temp)
    (root / 'workflow.json').write_text(json.dumps(dict(provider='qiniu', accessKey='fake-ak', secretKey='fake-sk', bucket='isolated', prefix='scope')))
    (root / 'workflow.json').chmod(0o600)
    qshell = root / 'qshell'
    qshell.write_text('''#!/usr/bin/env python3
from pathlib import Path
import hashlib, json, os, sys
args=sys.argv[1:]
if args[0]=='account': sys.exit(0)
with open(os.environ['TRACE'],'a') as f: f.write(json.dumps(args)+'\\n')
def opt(name): return next((v.split('=',1)[1] for v in args if v.startswith(name+'=')), '')
assert opt('--bucket')=='isolated'
if args[0]=='qdownload2':
    assert opt('--prefix')=='scope/images/docker/nginx/alpine.tar.zst'
    p=Path(opt('--dest-dir'))/opt('--prefix')
    p.parent.mkdir(parents=True,exist_ok=True)
    p.write_bytes(b'fixture-zstd-image')
    Path(str(p)+'.sha256').write_text(hashlib.sha256(p.read_bytes()).hexdigest()+'  '+p.name+'\\n')
    Path(str(p)+'.ref').write_text('docker.io/library/nginx:alpine')
elif args[0]=='qupload2': assert opt('--key-prefix')=='scope/images/'
else: raise AssertionError(args)
''')
    docker = root / 'docker'
    docker.write_text('''#!/bin/sh
if [ "$1" = save ]; then tar -cf "$3" --files-from /dev/null; fi
exit 0
''')
    zstd = root / 'zstd'
    zstd.write_text('''#!/bin/sh
while [ $# -gt 0 ]; do if [ "$1" = -o ]; then shift; printf 'fixture-zstd-image' > "$1"; fi; shift; done
exit 0
''')
    for p in [qshell, docker, zstd]:
        p.chmod(0o700)
    (root / 'images.txt').write_text('# existing list syntax\n\nnginx:alpine\n')
    env = {**os.environ, 'XFER_HOME': str(root), 'XFER_QSHELL': str(qshell), 'TRACE': str(root / 'trace'), 'PATH': str(root)+os.pathsep+os.environ['PATH']}
    for args in [['download', 'nginx:alpine', './one'], ['download', '@images.txt', './list'], ['upload', '@images.txt']]:
        p = subprocess.run([binary, *args], cwd=root, env=env, capture_output=True, text=True, timeout=30)
        print(f'$ xfer {" ".join(args)}\nexit={p.returncode}\n{p.stdout}{p.stderr}', flush=True)
        assert p.returncode == 0
    trace = [json.loads(line) for line in (root / 'trace').read_text().splitlines()]
    assert sum(row[0]=='qdownload2' for row in trace)==2
    assert sum(row[0]=='qupload2' for row in trace)==1
    print('PASS installed CLI image download, @list download/upload, legacy image key mapping and SHA check; qshell/docker/zstd are substitutes, real Docker image transfer not asserted')
    print(json.dumps(trace))
