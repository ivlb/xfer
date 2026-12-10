#!/usr/bin/env python3
"""Run page-provided Sync config in a disposable, egress-isolated Compose project."""
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import uuid
import re

page = sys.argv[1]
response = json.loads(subprocess.check_output([
    os.environ.get('ORCA_CLI_COMMAND', 'orca'), 'eval', '--page', page,
    '--expression', 'JSON.stringify(Object.fromEntries(["sync-build","sync-env","sync-config","sync-compose"].map(id=>[id,document.getElementById(id).textContent])))', '--json',
]))
assert response['ok'], response
blocks = json.loads(response['result']['result'])
assert 'hub.example.invalid' in blocks['sync-config'] and 'CHANGE_ME_HUB_TOKEN' in blocks['sync-env']
assert 'ADMIN_TOKEN=' not in blocks['sync-env'] and 'METRICS_TOKEN=' not in blocks['sync-env']
assert 'ADMIN_TOKEN_ENV' not in blocks['sync-config'] and 'METRICS_TOKEN_ENV' not in blocks['sync-config']
project = 'xfer-guide-' + uuid.uuid4().hex[:12]
with tempfile.TemporaryDirectory(prefix='xfer-sync-public-') as directory:
    root = Path(directory)
    subprocess.run(['sh', '-ec', blocks['sync-build']], cwd=root, check=True)
    print('PASS page HTTP image archive download, SHA256 verification, docker load and architecture inspection', flush=True)
    bad_download = re.sub(r'http://(?:127\.0\.0\.1|localhost):\d+', 'http://127.0.0.1:1', blocks['sync-build'])
    failed = subprocess.run(['sh', '-ec', bad_download], cwd=root, capture_output=True, text=True)
    assert failed.returncode != 0 and 'linux/amd64' not in failed.stdout, failed
    print('PASS failed archive download stops the command before docker load or successful architecture inspection', flush=True)
    for key, filename in [('sync-env', '.env'), ('sync-config', 'config.yaml'), ('sync-compose', 'compose.yaml')]:
        (root / filename).write_text(blocks[key])
    # Preserve the example service/config; isolate egress and avoid binding any host port.
    (root / 'isolation.yaml').write_text('services:\n  xfer-sync:\n    ports: !reset []\nnetworks:\n  default:\n    internal: true\n')
    base = ['docker', 'compose', '-p', project, '--env-file', '.env', '-f', 'compose.yaml', '-f', 'isolation.yaml']
    def compose(*args):
        return subprocess.check_output(base + list(args), cwd=root, text=True).strip()
    try:
        compose('config', '--quiet')
        print('PASS page Compose/config/.env extracted; isolated Compose config valid', flush=True)
        compose('run', '--pull', 'never', '--rm', '--no-deps', 'xfer-sync', 'check')
        print('PASS pinned local candidate image container check; public pull not asserted', flush=True)
        compose('up', '--pull', 'never', '-d', '--wait', '--wait-timeout', '60')
        print('PASS isolated Compose startup and healthy state', flush=True)
        compose('exec', '-T', 'xfer-sync', '/registry-sync', 'healthcheck')
        for endpoint in ['live', 'ready']:
            compose('exec', '-T', '-e', f'REGISTRY_SYNC_HEALTH_URL=http://127.0.0.1:8080/health/{endpoint}', 'xfer-sync', '/registry-sync', 'healthcheck')
            print(f'PASS /health/{endpoint} HTTP200 via in-container healthcheck', flush=True)
        container = compose('ps', '-q', 'xfer-sync')
        details = json.loads(subprocess.check_output(['docker', 'inspect', container]))[0]
        assert details['State']['Health']['Status'] == 'healthy'
        print('PASS running image ' + details['Config']['Image'], flush=True)
    finally:
        compose('down', '--volumes', '--remove-orphans')
        print('PASS removed only disposable project ' + project, flush=True)
