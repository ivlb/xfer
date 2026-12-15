#!/usr/bin/env python3
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tarfile
import urllib.error
import urllib.request
import uuid


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def verify(directory, module, version, revision, provider):
    source = json.loads((directory / 'source.json').read_text())
    require((source['module'], source['version'], source['revision']) == (module, version, revision),
            'Artifact identity mismatch')
    names = {'source.json'}
    if module == 'relay':
        for target in ('darwin-amd64', 'darwin-arm64', 'linux-amd64', 'linux-arm64'):
            archive = directory / f'xfer-{target}.tar.gz'
            names.update((archive.name, archive.name + '.sha256'))
            digest = hashlib.sha256(archive.read_bytes()).hexdigest()
            require((directory / (archive.name + '.sha256')).read_text().split() == [digest, archive.name],
                    f'Bad checksum: {target}')
            with tarfile.open(archive, 'r:gz') as bundle:
                require(sorted(bundle.getnames()) == ['release.json', 'xfer'] and
                        all(member.isfile() for member in bundle), 'Invalid Relay archive')
                info = json.load(bundle.extractfile('release.json'))
                require((info['version'], info['commit'], info['os'] + '-' + info['arch']) ==
                        (version, revision, target), 'Relay metadata mismatch')
    elif module == 'sync':
        names.add('xfer-sync-linux-amd64.tar.gz')
    else:
        names.add('xfer-web.tar.gz')
        if provider == 'gitea':
            names.add('xfer-web-linux-amd64.tar.gz')
    checksums = ''.join(f'{hashlib.sha256((directory / name).read_bytes()).hexdigest()}  {name}\n'
                        for name in sorted(names))
    require((directory / 'SHA256SUMS').read_text() == checksums, 'Incomplete or mismatched SHA256SUMS')
    return {name: (directory / name).read_bytes() for name in sorted(names | {'SHA256SUMS'})}


def api(url, method='GET', data=None, content_type='application/json'):
    if isinstance(data, dict):
        data = json.dumps(data).encode()
    request = urllib.request.Request(url, data=data, method=method, headers={
        'Content-Type': content_type, 'Accept': 'application/json',
    })
    request.add_unredirected_header('Authorization', 'Bearer ' + os.environ['RELEASE_TOKEN'])
    with urllib.request.urlopen(request, timeout=120) as response:
        return json.load(response)


def publish(provider, tag, revision, assets):
    github = provider == 'github'
    root = ('https://api.github.com/repos/ivlb/xfer' if github else
            'https://git.vlb.cn/api/v1/repos/hlb/xfer') + '/releases'
    marker = f'Xfer {tag} from {revision}'
    try:
        release = api(f'{root}/tags/{tag}')
    except urllib.error.HTTPError as error:
        if error.code != 404:
            raise
        release = api(root, 'POST', {'tag_name': tag, 'name': tag, 'target_commitish': revision,
                                     'body': marker, 'draft': True})
    require(release['tag_name'] == tag and release['body'] == marker, 'Release identity conflict')
    release_id = int(release['id'])
    endpoint = f'{root}/{release_id}'
    existing = {item['name']: item for item in release['assets']}
    require(existing.keys() <= assets.keys(), 'Unexpected existing release assets')
    for name, data in assets.items():
        if name in existing:
            item = existing[name]
            if github:
                require(item.get('digest') == 'sha256:' + hashlib.sha256(data).hexdigest(),
                        f'Existing asset conflict: {name}')
            else:
                with urllib.request.urlopen(item['browser_download_url'], timeout=120) as response:
                    require(response.read() == data, f'Existing asset conflict: {name}')
            continue
        require(release['draft'], 'Refusing to modify a published release')
        if github:
            url = f'https://uploads.github.com/repos/ivlb/xfer/releases/{release_id}/assets?name={name}'
            item = api(url, 'POST', data, 'application/octet-stream')
        else:
            boundary = uuid.uuid4().hex
            body = (f'--{boundary}\r\nContent-Disposition: form-data; name="attachment"; filename="{name}"\r\n'
                    'Content-Type: application/octet-stream\r\n\r\n').encode() + data + f'\r\n--{boundary}--\r\n'.encode()
            item = api(f'{endpoint}/assets?name={name}', 'POST', body, f'multipart/form-data; boundary={boundary}')
        require(item['name'] == name and item['size'] == len(data), f'Upload failed: {name}')
    if release['draft']:
        release = api(endpoint, 'PATCH', {'draft': False})
    require(not release['draft'], 'Release was not published')
    for item in api(endpoint)['assets']:
        name = item['name']
        with urllib.request.urlopen(item['browser_download_url'], timeout=120) as response:
            require(response.read() == assets.pop(name), f'Public download mismatch: {name}')
    require(not assets, 'Missing published assets')
    print(marker)


def main():
    provider = os.environ['CI_PROVIDER']
    repo = {'github': 'ivlb/xfer', 'gitea': 'hlb/xfer'}[provider]
    require(os.environ['GITHUB_REPOSITORY'] == repo and os.environ['GITHUB_EVENT_NAME'] in ('push', 'workflow_dispatch'),
            'Unexpected repository or event')
    revision = subprocess.check_output(['git', 'rev-parse', 'HEAD'], text=True).strip()
    require(revision == os.environ['GITHUB_SHA'], 'Wrong checkout')
    match = re.fullmatch(r'refs/tags/((?:(relay|sync|web)-)?v(\d+\.\d+\.\d+))', os.environ['GITHUB_REF'])
    require(match, 'Expected a module release tag')
    tag, module, version = match.groups()
    module = module or 'relay'
    expected = {'relay': Path('VERSION').read_text().strip(), 'sync': Path('apps/sync/VERSION').read_text().strip(),
                'web': json.loads(Path('apps/web/package.json').read_text())['version']}
    require(expected[module] == version, 'Version mismatch')
    assets = verify(Path('dist/release'), module, version, revision, provider)
    require(os.environ.get('RELEASE_TOKEN'), 'Missing release token')
    publish(provider, tag, revision, assets)


if __name__ == '__main__':
    main()
