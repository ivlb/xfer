import hashlib
import os
from pathlib import Path
import subprocess

root = Path('/tmp/xfer-candidate-20261210-2')
shim = root / 'arm-platform'
shim.mkdir(exist_ok=True)
(shim / 'uname').write_text('#!/bin/sh\ncase "$1" in -s) echo Darwin ;; -m) echo arm64 ;; esac\n')
(shim / 'uname').chmod(0o755)
destination = root / 'bin space/xfer'
before = hashlib.sha256(destination.read_bytes()).hexdigest()
env = {**os.environ, 'PATH': str(shim) + ':' + os.environ['PATH'],
       'XFER_VERSION': '0.1.0-local.20261210.2', 'XFER_INSTALL_DIR': str(destination.parent)}
env.pop('XFER_RELEASE_BASE_URL', None)
print('Darwin arm64 selector shim on native Intel Mac: run rendered HTTP installer; expected CPU refusal and unchanged native installation', flush=True)
p = subprocess.run(['sh', str(root / 'install.sh')], capture_output=True, text=True, env=env, timeout=60)
print(f'$ sh {root / "install.sh"}\nexit={p.returncode}\n{p.stdout}{p.stderr}', flush=True)
assert p.returncode == 1 and 'Xfer binary could not run' in p.stderr
assert hashlib.sha256(destination.read_bytes()).hexdigest() == before
print('PASS selected Darwin arm64 HTTP archive, SHA256 verification, CPU execution refusal and existing binary preservation; Darwin arm64 native execution remains unverified', flush=True)
