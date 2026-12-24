#!/usr/bin/env python3
from contextlib import redirect_stdout
import hashlib
import io
import json
import os
from pathlib import Path
import runpy
import sys
import tarfile
import tempfile
from unittest.mock import patch
import urllib.error
import urllib.parse
import urllib.request


script = runpy.run_path(str(Path(__file__).with_name('publish-original-relay.py')))
check = script['check']
revision = script['revision']
tag = script['tag']
targets = ('darwin-amd64', 'darwin-arm64', 'linux-amd64', 'linux-arm64')

with tempfile.TemporaryDirectory() as directory:
    root = Path(directory)
    inventory = []
    for target in targets:
        name = f'xfer-{target}.tar.gz'
        with tarfile.open(root / name, 'w:gz') as bundle:
            for filename, data in (
                    ('release.json', json.dumps(dict(version='0.3.0', commit=revision,
                                                     os=target.split('-')[0],
                                                     arch=target.split('-')[1])).encode()),
                    ('xfer', b'fixture')):
                info = tarfile.TarInfo(filename)
                info.size = len(data)
                bundle.addfile(info, io.BytesIO(data))
        checksum = hashlib.sha256((root / name).read_bytes()).hexdigest()
        (root / (name + '.sha256')).write_text(f'{checksum}  {name}\n')
        for filename in (name, name + '.sha256'):
            inventory.append(f'{hashlib.sha256((root / filename).read_bytes()).hexdigest()}  '
                             f'releases/0.3.0/{filename}\n')
    (root / 'legacy-web.sha256').write_text(''.join(inventory))
    check.__globals__['root'] = root
    assets = check(root)
    assert len(assets) == 8

    missing = root / 'xfer-linux-arm64.tar.gz.sha256'
    original = missing.read_bytes()
    missing.unlink()
    try:
        check(root)
        raise AssertionError('missing file accepted')
    except SystemExit:
        pass
    missing.write_bytes(original + b'corrupt')
    try:
        check(root)
        raise AssertionError('corrupt file accepted')
    except SystemExit:
        pass
    missing.write_bytes(original)

    main = script['main']
    main.__globals__['root'] = root
    calls = []
    fake = {'api': lambda url: {'object': {'type': 'commit', 'sha': '0' * 40}},
            'publish': lambda *args: calls.append(args)}
    with patch.object(runpy, 'run_path', return_value=fake), \
            patch.object(sys, 'argv', ['publish-original-relay.py', '--publish', str(root)]), \
            patch.dict(os.environ, {'RELEASE_TOKEN': 'fixture'}):
        try:
            main()
            raise AssertionError('wrong tag target accepted')
        except SystemExit:
            pass
        assert not calls
        fake['api'] = lambda url: {'object': {'type': 'commit', 'sha': revision}}
        output = io.StringIO()
        with redirect_stdout(output):
            main()
        assert len(calls) == 1 and calls[0][:3] == ('github', tag, revision)
        assert output.getvalue().count('Public readback SHA256 ') == 8

    marker = f'Xfer {tag} from {revision}'
    endpoint = 'https://api.github.com/repos/ivlb/xfer/releases'
    state = dict(release=None, bytes={}, uploads=0, corrupt_readback=False)

    def api(url, method='GET', data=None, content_type='application/json'):
        if url == endpoint + '/tags/' + tag and method == 'GET':
            if state['release'] is None:
                raise urllib.error.HTTPError(url, 404, 'missing', {}, None)
            return state['release']
        if url == endpoint and method == 'POST':
            assert state['release'] is None and data['target_commitish'] == revision
            state['release'] = dict(id=1, tag_name=tag, body=marker, draft=True, assets=[])
            return state['release']
        if url.startswith('https://uploads.github.com/repos/ivlb/xfer/releases/1/assets?name='):
            name = urllib.parse.parse_qs(urllib.parse.urlparse(url).query)['name'][0]
            item = dict(name=name, size=len(data), digest='sha256:' + hashlib.sha256(data).hexdigest(),
                        browser_download_url='https://downloads.example/' + name)
            state['bytes'][name] = data
            state['release']['assets'].append(item)
            state['uploads'] += 1
            return item
        if url == endpoint + '/1' and method == 'PATCH':
            state['release']['draft'] = data['draft']
            return state['release']
        if url == endpoint + '/1' and method == 'GET':
            return state['release']
        raise AssertionError((method, url))

    def download(url, timeout):
        name = url.rsplit('/', 1)[-1]
        data = state['bytes'][name]
        return io.BytesIO(data + (b'corrupt' if state['corrupt_readback'] else b''))

    release = runpy.run_path(str(Path(__file__).with_name('ci-release.py')))
    publish = release['publish']
    publish.__globals__['api'] = api
    with patch.object(urllib.request, 'urlopen', download):
        publish('github', tag, revision, dict(assets))
        assert state['uploads'] == 8 and not state['release']['draft']
        publish('github', tag, revision, dict(assets))
        assert state['uploads'] == 8
        state['release']['body'] = 'unrelated release'
        try:
            publish('github', tag, revision, dict(assets))
            raise AssertionError('release identity conflict accepted')
        except SystemExit:
            pass
        state['release']['body'] = marker
        state['release']['assets'][0]['digest'] = 'sha256:' + '0' * 64
        try:
            publish('github', tag, revision, dict(assets))
            raise AssertionError('conflicting asset accepted')
        except SystemExit:
            pass
        state['release']['assets'][0]['digest'] = 'sha256:' + hashlib.sha256(
            state['bytes'][state['release']['assets'][0]['name']]).hexdigest()
        state['corrupt_readback'] = True
        try:
            publish('github', tag, revision, dict(assets))
            raise AssertionError('corrupt public download accepted')
        except SystemExit:
            pass
        state['corrupt_readback'] = False
        state['release']['draft'] = True
        removed = state['release']['assets'].pop()
        del state['bytes'][removed['name']]
        publish('github', tag, revision, dict(assets))
        assert state['uploads'] == 9 and not state['release']['draft']
        removed = state['release']['assets'].pop()
        del state['bytes'][removed['name']]
        try:
            publish('github', tag, revision, dict(assets))
            raise AssertionError('published partial release was modified')
        except SystemExit:
            pass
        assert state['uploads'] == 9

print('PASS original Relay files, release conflicts, retry and public readback')
