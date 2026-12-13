#!/usr/bin/env python3
"""Normal CLI + real qshell against loopback only; synthetic files, PTY consent and exact deletion."""
import argparse
import base64
import hashlib
import importlib.util
import io
import json
import os
from pathlib import Path
import pty
import select
import shlex
import signal
import subprocess
import tarfile
import time
import urllib.parse

spec = importlib.util.spec_from_file_location('uploads', Path(__file__).with_name('test-upload-resume.py'))
uploads = importlib.util.module_from_spec(spec)
spec.loader.exec_module(uploads)


def etag(data):
    blocks = [hashlib.sha1(data[n:n + (4 << 20)]).digest() for n in range(0, len(data), 4 << 20)]
    blocks = blocks or [hashlib.sha1(b'').digest()]
    digest = b'\x16' + blocks[0] if len(blocks) == 1 else b'\x96' + hashlib.sha1(b''.join(blocks)).digest()
    return base64.urlsafe_b64encode(digest).decode()


def decoded(value):
    return base64.urlsafe_b64decode(value + '===').decode()


class Handler(uploads.Handler):
    def info(self, key):
        data = self.server.objects[key].read_bytes()
        return dict(key=key, hash=etag(data), fsize=len(data), putTime=17000000000000000, mimeType='application/octet-stream', type=0)

    def event(self, method, path, **extra):
        event = dict(method=method, path=path, **extra)
        self.server.events.append(event)
        with (self.server.root / 'events.jsonl').open('a') as out:
            out.write(json.dumps(event) + '\n')

    def do_GET(self):
        url = urllib.parse.urlsplit(self.path)
        query = urllib.parse.parse_qs(url.query)
        if url.path.endswith('/query'):
            self.event('GET', url.path)
            endpoint = '127.0.0.1:' + str(self.server.server_port)
            domains = dict(domains=[endpoint], acc=dict(main=[endpoint]), src=dict(main=[endpoint]))
            region = dict(region='z0', ttl=3600, **{k: domains for k in ('up', 'io', 'rs', 'rsf', 'api', 'uc', 'io_src')})
            return self.answer(200, dict(hosts=[region], **region))
        self.event('GET', url.path, query=query)
        if url.path in ('/list', '/v2/list'):
            if getattr(self.server, 'fail_list', False):
                return self.answer(403, {'error': 'fixture forbidden'})
            prefix = query.get('prefix', [''])[0]
            keys = sorted(k for k in self.server.objects if k.startswith(prefix))
            limit = int(query.get('limit', ['1000'])[0])
            items = [self.info(k) for k in keys[:limit]]
            if getattr(self.server, 'bad_key', None):
                item = dict(items[0])
                item['key'] = self.server.bad_key
                items = [item]
            return self.answer(200, dict(items=items, marker=''))
        if url.path.endswith('/domains'):
            return self.answer(200, ['127.0.0.1:' + str(self.server.server_port)])
        key = urllib.parse.unquote(url.path.lstrip('/'))
        if key not in self.server.objects:
            return self.answer(404, {'error': 'fixture route unknown', 'path': self.path})
        if getattr(self.server, 'download_fail', False):
            return self.answer(401, {'error': 'fixture download forbidden'})
        if getattr(self.server, 'hold_download', False):
            time.sleep(5)
        data = self.server.objects[key].read_bytes()
        if getattr(self.server, 'corrupt_download', False):
            data = b'X' + data[1:]
        range_header = self.headers.get('Range')
        if range_header:
            start, end = range_header.removeprefix('bytes=').split('-')
            start, end = int(start), int(end) if end else len(data) - 1
            self.send_response(206)
            self.send_header('Content-Range', f'bytes {start}-{end}/{len(data)}')
            data = data[start:end + 1]
        else:
            self.send_response(200)
        self.send_header('Content-Length', str(len(data)))
        self.send_header('Etag', etag(self.server.objects[key].read_bytes()))
        self.end_headers()
        self.wfile.write(data)
        if getattr(self.server, 'change_after_download', False) and range_header != 'bytes=0-0':
            replacement = self.server.root / ('changed-' + str(time.time_ns()))
            replacement.write_bytes(b'changed after completed download')
            self.server.objects[key] = replacement

    def do_POST(self):
        path = urllib.parse.urlsplit(self.path).path
        if path.startswith('/list'):
            self.read_body()
            return self.do_GET()
        if path == '/v2/bucketInfo':
            self.read_body()
            self.event('POST', path)
            return self.answer(200, dict(private=0, region='z0', source='', ctime='2026-01-01T00:00:00Z'))
        if path == '/batch':
            body = self.read_body().decode()
            self.event('POST', path, body=body)
            result = []
            for op in urllib.parse.parse_qs(body).get('op', []):
                if op.startswith('/delete/'):
                    key = decoded(op[len('/delete/'):]).split(':', 1)[1]
                    self.event('DELETE', key)
                    if key == getattr(self.server, 'fail_delete', None):
                        result.append(dict(code=403, data={'error': 'fixture delete forbidden'}))
                    elif key not in self.server.objects:
                        result.append(dict(code=612, data={'error': 'no such file'}))
                    else:
                        del self.server.objects[key]
                        result.append(dict(code=200, data={}))
                    continue
                key = decoded(op.split('/stat/')[-1]).split(':', 1)[1]
                result.append(dict(code=200, data=self.info(key)) if key in self.server.objects else dict(code=612, data={'error': 'no such file'}))
            return self.answer(200, result)
        if path.startswith('/delete/'):
            self.read_body()
            key = decoded(path[len('/delete/'):]).split(':', 1)[1]
            self.event('DELETE', key)
            if key == getattr(self.server, 'fail_delete', None):
                return self.answer(403, {'error': 'fixture delete forbidden'})
            if key not in self.server.objects:
                return self.answer(612, {'error': 'no such file'})
            del self.server.objects[key]
            return self.answer(200, {})
        return super().do_POST()

    def do_CONNECT(self):
        self.event('CONNECT', self.path)
        self.send_error(403, 'fixture never permits external TLS')


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('binary', type=Path)
    parser.add_argument('root', type=Path)
    parser.add_argument('--before', action='store_true')
    parser.add_argument('--source', type=Path, help='Reuse the exact synthetic input for before/after comparison')
    args = parser.parse_args()
    root = args.root.resolve()
    uploads.Handler = Handler
    srv, wrapper = uploads.setup(root / 'server')
    home, sender, receiver = [root / name for name in ('home', 'sender', 'receiver')]
    for directory in (home, sender, receiver):
        directory.mkdir(parents=True)
    cfg = dict(provider='qiniu', accessKey='fixture-ak', secretKey='fixture-sk', bucket='fixture', prefix='isolated/team')
    (home / 'workflow.json').write_text(json.dumps(cfg))
    (home / 'workflow.json').chmod(0o600)
    # Isolate actual qshell state, including login and downloader records, from user HOME.
    env = dict(os.environ, HOME=str(home), XFER_HOME=str(home), XFER_QSHELL=str(wrapper), DELETE_REMOTE_AFTER_DOWNLOAD='1')
    for name in ('OVERWRITE', 'XFER_UPLOAD_IMAGE_SOURCE', 'DELETE_LOCAL_AFTER_UPLOAD', 'CI', 'CONTINUOUS_INTEGRATION', 'GITHUB_ACTIONS'):
        env.pop(name, None)
    binary = str(args.binary.resolve())
    runs = []

    def run(label, argv, answer=None, cwd=receiver, pipe=None, cancel=False, tty=False, hold_pipe=False, extra=None):
        start = len(srv.events)
        command = [binary, *argv]
        process_env = {**env, **(extra or {})}
        if answer is None and not tty:
            proc = subprocess.Popen(command, cwd=cwd, env=process_env, stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
            if hold_pipe:
                proc.wait(timeout=35)
                output = proc.stdout.read()
                proc.stdin.close()
            else:
                output = proc.communicate(input=pipe, timeout=35)[0]
        else:
            master, slave = pty.openpty()
            proc = subprocess.Popen(command, cwd=cwd, env=process_env, stdin=slave, stdout=slave, stderr=slave)
            os.close(slave)
            output, sent, canceled = b'', False, False
            deadline = time.monotonic() + 45
            while proc.poll() is None:
                assert time.monotonic() < deadline, ('timeout', output)
                if select.select([master], [], [], .05)[0]:
                    try:
                        output += os.read(master, 65536)
                    except OSError:
                        pass
                if answer is not None and not sent and '[y/N]'.encode() in output:
                    # No provider request may precede consent.
                    assert len(srv.events) == start
                    os.write(master, (answer + '\n').encode())
                    sent = True
                if cancel and sent and not canceled and any(e['method'] == 'GET' and e['path'].endswith('.dmg') for e in srv.events[start:]):
                    proc.send_signal(signal.SIGINT)
                    canceled = True
            while select.select([master], [], [], .05)[0]:
                try:
                    chunk = os.read(master, 65536)
                    if not chunk:
                        break
                    output += chunk
                except OSError:
                    break
            os.close(master)
            if answer is not None:
                assert sent, output
            else:
                assert b'[y/N]' not in output
        text = output.decode(errors='replace')
        (root / (label + '.txt')).write_text('$ ' + shlex.join(['xfer', *argv]) + '\nexit=' + str(proc.returncode) + '\n' + text)
        record = dict(label=label, argv=argv, exit=proc.returncode, events=srv.events[start:])
        runs.append(record)
        print(label, proc.returncode, text[-600:], flush=True)
        return record

    def put(key, content):
        path = root / ('object-' + str(len(srv.objects)) + '-' + str(time.time_ns()))
        path.write_bytes(content)
        srv.objects[key] = path

    def deletes(record):
        return [e['path'] for e in record['events'] if e['method'] == 'DELETE']

    name = 'GrokBuild-darwin-x64.dmg'
    key = cfg['prefix'] + '/files/' + name
    content = args.source.read_bytes() if args.source else os.urandom((4 << 20) + 121)
    (sender / name).write_bytes(content)
    assert run('upload-dmg', ['upload', './' + name], cwd=sender)['exit'] == 0
    assert srv.objects[key].read_bytes() == content
    put(key + '.neighbour', b'do not receive or delete this prefix neighbour')
    unknown = run('unknown', ['down'])
    machine = run('unknown-json', ['down', '--json'])
    assert unknown['exit'] == machine['exit'] == 2
    assert json.loads((root / 'unknown-json.txt').read_text().split('\n', 2)[2])['errorCode'] == 'INVALID_CONFIG'
    first = run('download-dmg', ['download', name])
    if args.before:
        assert first['exit'] != 0 and not (receiver / name).exists()
        raw = root / 'baseline-image.tar'
        with tarfile.open(raw, 'w') as archive:
            item = tarfile.TarInfo('manifest.json')
            item.size = 2
            archive.addfile(item, io.BytesIO(b'[]'))
        compressed = subprocess.check_output(['zstd', '-q', '-c', str(raw)])
        image = cfg['prefix'] + '/images/docker/nginx/alpine.tar.zst'
        put(image, compressed)
        put(image + '.ref', b'nginx:alpine\n')
        put(image + '.sha256', hashlib.sha256(compressed).hexdigest().encode() + b'  alpine.tar.zst\n')
        record = run('baseline-image', ['download', 'nginx:alpine', str(receiver / 'image')])
        assert record['exit'] == 0 and (receiver / 'image' / image).read_bytes() == compressed
        (root / 'report.json').write_text(json.dumps(dict(source_sha256=hashlib.sha256(content).hexdigest(), runs=runs), indent=2))
        srv.shutdown()
        return
    assert first['exit'] == 0 and (receiver / name).read_bytes() == content and not deletes(first)
    assert not any('/images/' in str(e) for e in first['events'])
    assert any(e.get('query', {}).get('prefix') == [key] and e['query'].get('limit') == ['1'] for e in first['events'])
    conflict = run('conflict-yes', ['download', name], answer='yes')
    assert conflict['exit'] != 0 and not deletes(conflict) and srv.objects[key].read_bytes() == content
    for label, answer in [('no', 'n'), ('enter', ''), ('yes', 'yes')]:
        dest = receiver / label
        record = run(label, ['download', name, str(dest)], answer=answer)
        assert record['exit'] == 0 and (dest / name).read_bytes() == content
        assert deletes(record) == ([key] if label == 'yes' else [])
    put(key, content)
    record = run('pipe-no', ['download', name, str(receiver / 'pipe')], pipe=b'y\n')
    assert record['exit'] == 0 and not deletes(record)
    record = run('explicit-non-interactive', ['download', name, str(receiver / 'non-interactive'), '--non-interactive'], pipe=b'yes\n')
    assert record['exit'] == 0 and not deletes(record)
    record = run('tty-non-interactive', ['download', name, str(receiver / 'tty-non-interactive'), '--non-interactive'], tty=True)
    assert record['exit'] == 0 and not deletes(record)
    record = run('open-pipe', ['download', name, str(receiver / 'open-pipe')], hold_pipe=True)
    assert record['exit'] == 0 and not deletes(record)
    for signal_name in ('CI', 'CONTINUOUS_INTEGRATION', 'GITHUB_ACTIONS'):
        record = run('tty-' + signal_name.lower(), ['download', name, str(receiver / signal_name)], tty=True, extra={signal_name: 'true'})
        assert record['exit'] == 0 and not deletes(record) and (receiver / signal_name / name).read_bytes() == content
    record = run('tty-ci-false', ['download', name, str(receiver / 'ci-false')], answer='n', extra={'CI': 'false', 'CONTINUOUS_INTEGRATION': '0', 'GITHUB_ACTIONS': 'false'})
    assert record['exit'] == 0 and not deletes(record)
    for label, attribute in [('download-failure', 'download_fail'), ('bad-hash', 'corrupt_download'), ('permission', 'fail_list')]:
        setattr(srv, attribute, True)
        record = run(label, ['download', name, str(receiver / label)], answer='y')
        assert record['exit'] != 0 and not deletes(record) and key in srv.objects
        setattr(srv, attribute, False)
    srv.hold_download = True
    record = run('cancel', ['download', name, str(receiver / 'cancel')], answer='y', cancel=True)
    assert record['exit'] == 130 and not deletes(record)
    srv.hold_download = False
    # Deletion failure keeps a complete verified local file.
    srv.fail_delete = key
    record = run('delete-failure', ['download', name, str(receiver / 'delete-failure')], answer='y')
    assert record['exit'] != 0 and (receiver / 'delete-failure' / name).read_bytes() == content and key in srv.objects
    assert 'fixture delete forbidden' not in (root / 'delete-failure.txt').read_text()
    srv.fail_delete = None
    srv.change_after_download = True
    record = run('remote-changed', ['download', name, str(receiver / 'remote-changed')], answer='y')
    assert record['exit'] != 0 and not deletes(record) and (receiver / 'remote-changed' / name).read_bytes() == content
    srv.change_after_download = False
    put(key, content)
    # Real zstd + synthetic tar; no Docker daemon or real image used.
    raw = root / 'image.tar'
    with tarfile.open(raw, 'w') as archive:
        directory = tarfile.TarInfo('blobs/')
        directory.type = tarfile.DIRTYPE
        archive.addfile(directory)
        data = b'[]'
        item = tarfile.TarInfo('manifest.json')
        item.size = len(data)
        archive.addfile(item, io.BytesIO(data))
    compressed = subprocess.check_output(['zstd', '-q', '-c', str(raw)])
    image = cfg['prefix'] + '/images/docker/nginx/alpine.tar.zst'
    tools = root / 'tools'
    tools.mkdir()
    docker = tools / 'docker'
    docker.write_text('#!/bin/sh\ncase "$1" in\n image) exit 0 ;;\n save) cp "$FIXTURE_TAR" "$3" ;;\n load) if [ $# = 1 ]; then cat >/dev/null; fi ;;\n *) exit 98 ;;\nesac\n')
    docker.chmod(0o700)
    env.update(PATH=str(tools) + os.pathsep + os.environ['PATH'], FIXTURE_TAR=str(raw))
    record = run('upload-image', ['upload', 'nginx:alpine'])
    assert record['exit'] == 0
    assert all(image + suffix in srv.objects for suffix in ('', '.ref', '.sha256'))
    compressed = srv.objects[image].read_bytes()
    sidecar = hashlib.sha256(compressed).hexdigest().encode() + b'  alpine.tar.zst\n'
    def image_objects(bad=False):
        put(image, compressed)
        put(image + '.ref', b'nginx:alpine\n')
        put(image + '.sha256', b'0' * 64 if bad else sidecar)
    image_objects()
    record = run('image-no', ['download', 'nginx:alpine', str(receiver / 'image-no')], answer='n')
    assert record['exit'] == 0 and not deletes(record)
    assert (receiver / 'image-no' / image).read_bytes() == compressed
    record = run('image-yes', ['download', 'docker.io/library/nginx:alpine', str(receiver / 'image-yes')], answer='y')
    assert record['exit'] == 0 and deletes(record) == [image, image + '.ref', image + '.sha256']
    image_objects(True)
    record = run('image-bad-sha', ['download', 'nginx:alpine', str(receiver / 'image-bad')], answer='y')
    assert record['exit'] != 0 and not deletes(record)
    for label, bad_archive in [('bad-zstd', b'not a zstd frame'), ('bad-tar', subprocess.check_output(['zstd', '-q', '-c'], input=b'not a tar stream'))]:
        put(image, bad_archive)
        put(image + '.sha256', hashlib.sha256(bad_archive).hexdigest().encode())
        record = run(label, ['download', 'nginx:alpine', str(receiver / label)], answer='y')
        assert record['exit'] != 0 and not deletes(record)
    image_objects()
    srv.fail_delete = image + '.ref'
    record = run('image-partial-delete', ['download', 'nginx:alpine', str(receiver / 'image-partial')], answer='y')
    assert record['exit'] != 0 and deletes(record) == [image, image + '.ref'] and image not in srv.objects and image + '.sha256' in srv.objects
    assert (receiver / 'image-partial' / image).read_bytes() == compressed
    srv.fail_delete = None
    record = run('partial-repeat', ['download', 'nginx:alpine', str(receiver / 'repeat')], answer='y')
    assert record['exit'] != 0 and not deletes(record) and image + '.sha256' in srv.objects
    image_objects()
    listing = root / 'images.txt'
    listing.write_text('# existing image list syntax\nnginx:alpine\n')
    record = run('old-image-list', ['download', '@' + str(listing), str(receiver / 'list')])
    assert record['exit'] == 0 and not deletes(record)
    record = run('prefix-image-yes', ['download', 'prefix', image, str(receiver / 'prefix-image')], answer='y')
    assert record['exit'] == 0 and deletes(record) == [image, image + '.ref', image + '.sha256']
    image_objects(True)
    record = run('prefix-image-bad-sha', ['download', 'prefix', image, str(receiver / 'prefix-image-bad')], answer='y')
    assert record['exit'] != 0 and not deletes(record)
    image_objects()
    record = run('prefix-sidecar-yes', ['download', 'prefix', image + '.sha256', str(receiver / 'prefix-sidecar')], answer='y')
    assert record['exit'] != 0 and not deletes(record) and image in srv.objects
    # Old bulk files and explicit-prefix syntax keep layout and boundaries.
    run('old-files-directory', ['download', './bulk'])
    record = run('old-prefix', ['download', 'prefix', cfg['prefix'] + '/files/', str(receiver / 'legacy')])
    assert record['exit'] == 0 and (receiver / 'legacy' / key).read_bytes() == content
    (root / 'report.json').write_text(json.dumps(dict(source_sha256=hashlib.sha256(content).hexdigest(), received_sha256=hashlib.sha256((receiver / name).read_bytes()).hexdigest(), runs=runs, boundary='loopback HTTP, actual CLI and qshell, synthetic DMG/tar; no cloud operations'), indent=2))
    srv.shutdown()


if __name__ == '__main__':
    main()
