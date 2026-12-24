#!/usr/bin/env python3
"""Check frozen Relay 0.3.0 files; publish only with --publish and the exact public tag."""
import hashlib
import json
import os
from pathlib import Path
import runpy
import sys
import tarfile


revision = '5c10e5a82a932cd3636b5405822151806d08cfe3'
tag = 'relay-v0.3.0'
root = Path(__file__).resolve().parent


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def check(directory):
    entries = {}
    for line in (root / 'legacy-web.sha256').read_text().splitlines():
        digest, path = line.split()
        if path.startswith('releases/0.3.0/'):
            entries[Path(path).name] = digest
    require(len(entries) == 8, 'Expected eight frozen Relay files in legacy inventory')
    assets = {}
    for name, digest in entries.items():
        path = directory / name
        require(path.is_file(), f'Missing original file: {name}')
        data = path.read_bytes()
        require(hashlib.sha256(data).hexdigest() == digest, f'Original file mismatch: {name}')
        assets[name] = data
    for target in ('darwin-amd64', 'darwin-arm64', 'linux-amd64', 'linux-arm64'):
        name = f'xfer-{target}.tar.gz'
        require(assets[name + '.sha256'].decode().split() ==
                [hashlib.sha256(assets[name]).hexdigest(), name], f'Bad checksum: {name}')
        with tarfile.open(directory / name, 'r:gz') as bundle:
            require(sorted(bundle.getnames()) == ['release.json', 'xfer'] and
                    all(member.isfile() for member in bundle), f'Invalid archive: {name}')
            info = json.load(bundle.extractfile('release.json'))
            require((info['version'], info['commit'], info['os'] + '-' + info['arch']) ==
                    ('0.3.0', revision, target), f'Wrong archive identity: {name}')
    return assets


def main():
    require(len(sys.argv) == 2 or (len(sys.argv) == 3 and sys.argv[1] == '--publish'),
            'Usage: publish-original-relay.py [--publish] <original-files-directory>')
    assets = check(Path(sys.argv[-1]))
    if len(sys.argv) == 2:
        print('Verified eight original Relay 0.3.0 files; no network or publication.')
        return
    require(os.environ.get('RELEASE_TOKEN'), 'RELEASE_TOKEN is required for publication')
    release = runpy.run_path(str(root / 'ci-release.py'))
    ref = release['api'](f'https://api.github.com/repos/ivlb/xfer/git/ref/tags/{tag}')
    require(ref['object']['type'] == 'commit' and ref['object']['sha'] == revision,
            'Tag must be a lightweight ref to the original public commit')
    digests = {name: hashlib.sha256(data).hexdigest() for name, data in assets.items()}
    release['publish']('github', tag, revision, assets)
    for name, digest in sorted(digests.items()):
        print(f'Public readback SHA256 {digest}  {name}')


if __name__ == '__main__':
    main()
