#!/usr/bin/env python3
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tarfile
import tempfile
import urllib.request


site = 'https://xfer.vlb.cn'
downloads = 'https://github.com/ivlb/xfer/releases/download'
output = Path('apps/web/dist')
backup = Path('dist/previous-web')
manifest = Path('scripts/legacy-web.sha256')


def fetch(url, digest=None):
    request = urllib.request.Request(url, headers={'User-Agent': 'Xfer-Web-Release/1.0 (+https://github.com/ivlb/xfer)'})
    with urllib.request.urlopen(request, timeout=90) as response:
        data = response.read()
    if not data or (digest and hashlib.sha256(data).hexdigest() != digest):
        raise ValueError(f'Empty or corrupt file: {url}')
    return data


def legacy_inventory(text):
    inventory = {}
    for line in text.splitlines():
        digest, name = line.split()
        if not re.fullmatch(r'[0-9a-f]{64}', digest) or name in inventory or not re.fullmatch(
                r'releases/(?:[a-zA-Z0-9][a-zA-Z0-9_.-]*/)+[a-zA-Z0-9][a-zA-Z0-9_.-]*', name):
            raise ValueError(f'Invalid historical file: {name}')
        inventory[name] = digest
    if (not any(name.startswith('releases/latest/') for name in inventory)
            or not any(name.startswith('releases/xfer-sync/') for name in inventory)
            or not any(re.match(r'releases/\d', name) for name in inventory)):
        raise ValueError('Missing historical latest, Sync or fixed release inventory')
    for name in inventory:
        if name.endswith('.tar.gz') and name + '.sha256' not in inventory:
            raise ValueError(f'Missing legacy checksum: {name}')
    return inventory


def import_inventory(source):
    entries = json.loads(source.read_text())
    text = ''.join(f"{item['sha256']}  {item['path']}\n" for item in entries
                   if item['path'].startswith('releases/'))
    inventory = legacy_inventory(text)
    if manifest.exists() and not legacy_inventory(manifest.read_text()).items() <= inventory.items():
        raise ValueError('Refusing to drop or replace historical files')
    manifest.write_text(text)


def verify_installer():
    with tempfile.TemporaryDirectory() as directory:
        subprocess.run(['sh', 'scripts/entrypoint.sh', '--render', directory, 'public/install.sh'],
                       cwd='apps/web', check=True, env={'PATH': os.environ['PATH'], 'XFER_PROFILE': 'github',
                       'XFER_VERSION': Path('VERSION').read_text().strip(),
                       'XFER_SYNC_VERSION': Path('apps/sync/VERSION').read_text().strip()})
        for name in ('install.sh', 'site-config.json'):
            if (output / name).read_bytes() != (Path(directory) / name).read_bytes():
                raise ValueError(f'Web artifact differs from checked-out source: {name}')


def verify_downloads():
    relay = Path('VERSION').read_text().strip()
    sync = Path('apps/sync/VERSION').read_text().strip()
    for target in ('linux-amd64', 'linux-arm64', 'darwin-amd64', 'darwin-arm64'):
        name = f'xfer-{target}.tar.gz'
        url = f'{downloads}/relay-v{relay}/{name}'
        digest, filename = fetch(url + '.sha256').decode().split()
        if name != filename:
            raise ValueError(f'Invalid checksum filename: {filename}')
        fetch(url, digest)
    base = f'{downloads}/sync-v{sync}'
    sums = fetch(base + '/SHA256SUMS').decode().splitlines()
    name = 'xfer-sync-linux-amd64.tar.gz'
    digest, = [line.split()[0] for line in sums if line.split()[1] == name]
    fetch(f'{base}/{name}', digest)


def stage():
    inventory = legacy_inventory(manifest.read_text())
    package = Path('dist/ci/web')
    source = json.loads((package / 'source.json').read_text())
    if source['module'] != 'web' or source['revision'] != os.environ['GITHUB_SHA']:
        raise ValueError('Unexpected Web artifact')
    expected = ''.join(f'{hashlib.sha256((package / name).read_bytes()).hexdigest()}  {name}\n'
                       for name in ('source.json', 'xfer-web.tar.gz'))
    if (package / 'SHA256SUMS').read_text() != expected:
        raise ValueError('Web artifact checksum mismatch')
    verify_downloads()
    output.mkdir(exist_ok=False)
    with tarfile.open(package / 'xfer-web.tar.gz', 'r:gz') as bundle:
        if any(not (entry.isdir() or entry.isfile()) for entry in bundle):
            raise ValueError('Expected static files only')
        bundle.extractall(output, filter='data')
    verify_installer()
    backup.mkdir(exist_ok=False)
    previous_installer = fetch(f'{site}/install.sh')
    if not previous_installer.startswith(b'#!'):
        raise ValueError('Expected a live installer for rollback')
    (backup / 'install.sh').write_bytes(previous_installer)
    for directory in (backup, output):
        digest = hashlib.sha256((directory / 'install.sh').read_bytes()).hexdigest()
        print(f'{directory}/install.sh SHA256: {digest}')
    for name, digest in inventory.items():
        data = fetch(f'{site}/{name}', digest)
        previous = backup / name
        previous.parent.mkdir(parents=True, exist_ok=True)
        previous.write_bytes(data)
        path = output / name
        path.parent.mkdir(parents=True, exist_ok=True)
        with path.open('xb') as destination:
            destination.write(data)
    if not (output / 'index.html').is_file() or downloads not in (output / 'install.sh').read_text():
        raise ValueError('Expected public site and GitHub installer')


def verify_site(directory):
    for path in sorted(directory.rglob('*')):
        if path.is_file():
            name = path.relative_to(directory).as_posix()
            url = site + '/' + ('' if name == 'index.html' else name)
            fetch(url, hashlib.sha256(path.read_bytes()).hexdigest())


if __name__ == '__main__':
    if len(sys.argv) == 3 and sys.argv[1] == '--import-legacy':
        import_inventory(Path(sys.argv[2]))
    elif sys.argv[1:] == ['--verify']:
        verify_site(output)
    elif sys.argv[1:] == ['--verify-rollback']:
        verify_site(backup)
    elif len(sys.argv) == 1:
        stage()
    else:
        raise SystemExit('Expected --verify, --verify-rollback or --import-legacy <staged-manifest.json>')
