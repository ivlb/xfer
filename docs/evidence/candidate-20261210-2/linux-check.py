import json
import shlex
import subprocess

command = ['docker', 'run', '--pull', 'never', '--rm',
           '-e', 'XFER_HOME=/tmp/xfer-home', '-e', 'XFER_INSTALL_DIR=/tmp/bin',
           '-e', 'XFER_VERSION=0.1.0-local.20261210.2',
           '-e', 'XFER_RELEASE_BASE_URL=http://host.docker.internal:4174/releases',
           'golang:1.27.3-bookworm', 'sh', '-c',
           'set -eu; uname -m; curl -fsSL --connect-timeout 5 --max-time 30 http://host.docker.internal:4174/install.sh -o /tmp/install.sh; sh /tmp/install.sh; /tmp/bin/xfer version --json; /tmp/bin/xfer doctor --json; set +e; /tmp/bin/xfer test --json; result=$?; set -e; echo TEST_EXIT=$result; test "$result" = 2']
print('$ ' + shlex.join(command), flush=True)
p = subprocess.run(command, capture_output=True, text=True, timeout=100)
print(f'exit={p.returncode}\n{p.stdout}{p.stderr}', flush=True)
assert p.returncode == 0
version = next(json.loads(line) for line in p.stdout.splitlines() if line.startswith('{') and '"version"' in line)
assert version['os'] == 'linux' and version['arch'] == 'amd64' and version['commit'] == '9134e6d74fc300e86f765a7e95f601194e9e5005', version
print('PASS native Linux amd64 VM container: HTTP install, version metadata, doctor, missing-config exit 2; no image pulled', flush=True)
command = ['docker', 'run', '--pull', 'never', '--rm', '--network', 'none',
           '-v', '/tmp/xfer-candidate-20261210-2/linux-arm64:/candidate:ro',
           '--entrypoint', '/candidate/xfer', 'golang:1.27.3-bookworm', 'version', '--json']
print('$ ' + shlex.join(command), flush=True)
p = subprocess.run(command, capture_output=True, text=True, timeout=20)
print(f'exit={p.returncode}\n{p.stdout}{p.stderr}', flush=True)
if p.returncode == 0:
    version = json.loads(p.stdout)
    assert version['os'] == 'linux' and version['arch'] == 'arm64'
    print('PASS Linux arm64 execution via already available host emulation on x86_64 VM', flush=True)
    command = ['docker', 'run', '--pull', 'never', '--rm',
               '-e', 'XFER_HOME=/tmp/xfer-home', '-e', 'XFER_INSTALL_DIR=/tmp/bin',
               '-e', 'XFER_VERSION=0.1.0-local.20261210.2',
               '-e', 'XFER_RELEASE_BASE_URL=http://host.docker.internal:4174/releases',
               'golang:1.27.3-bookworm', 'sh', '-c',
               'set -eu; mkdir /tmp/platform; printf \'#!/bin/sh\\ncase "$1" in -s) echo Linux ;; -m) echo aarch64 ;; esac\\n\' > /tmp/platform/uname; chmod +x /tmp/platform/uname; export PATH="/tmp/platform:$PATH"; curl -fsSL --connect-timeout 5 --max-time 30 http://host.docker.internal:4174/install.sh -o /tmp/install.sh; sh /tmp/install.sh; /tmp/bin/xfer version --json; /tmp/bin/xfer doctor --json; set +e; /tmp/bin/xfer test --json; result=$?; set -e; echo TEST_EXIT=$result; test "$result" = 2']
    print('$ ' + shlex.join(command), flush=True)
    p = subprocess.run(command, capture_output=True, text=True, timeout=100)
    print(f'exit={p.returncode}\n{p.stdout}{p.stderr}', flush=True)
    assert p.returncode == 0
    version = next(json.loads(line) for line in p.stdout.splitlines() if line.startswith('{') and '"version"' in line)
    assert version['arch'] == 'arm64' and version['commit'] == '9134e6d74fc300e86f765a7e95f601194e9e5005'
    print('PASS Linux arm64 HTTP installation, doctor and missing-config exit 2 via existing binfmt emulation; installer uname shim selects aarch64, guest kernel remains x86_64; not native ARM hardware', flush=True)
else:
    print('UNVERIFIED Linux arm64 execution: existing container host cannot run the binary; cross-build, machine type, metadata and HTTP SHA256 verified separately', flush=True)
