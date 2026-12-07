#!/usr/bin/env python3
"""Run page-provided Sync config in a disposable, egress-isolated Compose project."""
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import uuid

page = sys.argv[1]
response = json.loads(subprocess.check_output([
    os.environ.get('ORCA_CLI_COMMAND', 'orca'), 'eval', '--page', page,
    '--expression', 'JSON.stringify(Object.fromEntries(["sync-env","sync-config","sync-compose"].map(id=>[id,document.getElementById(id).textContent])))', '--json',
]))
assert response['ok'], response
blocks = json.loads(response['result']['result'])
assert 'hub.example.invalid' in blocks['sync-config'] and 'CHANGE_ME_HUB_TOKEN' in blocks['sync-env']
project = 'xfer-guide-' + uuid.uuid4().hex[:12]
with tempfile.TemporaryDirectory(prefix='xfer-sync-public-') as directory:
    root = Path(directory)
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
        compose('run', '--rm', '--no-deps', 'xfer-sync', 'check')
        print('PASS pinned public image container check', flush=True)
        compose('up', '-d', '--wait', '--wait-timeout', '60')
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
