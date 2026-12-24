#!/usr/bin/env python3
import hashlib
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import runpy
from threading import Thread
import urllib.error
import urllib.request


user_agent = 'Xfer-Web-Release/1.0 (+https://github.com/ivlb/xfer)'
installer = b'#!/bin/sh\necho xfer\n'
fetch = runpy.run_path('scripts/stage-web.py')['fetch']


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path == '/forbidden' or self.headers.get('User-Agent') != user_agent:
            self.send_response(403)
            self.end_headers()
            return
        body = b'' if self.path == '/empty' else installer
        self.send_response(200)
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *_):
        pass


server = ThreadingHTTPServer(('127.0.0.1', 0), Handler)
thread = Thread(target=server.serve_forever, daemon=True)
thread.start()
base = f'http://127.0.0.1:{server.server_port}'
try:
    try:
        urllib.request.urlopen(base + '/install.sh')
        raise AssertionError('Default urllib request was accepted')
    except urllib.error.HTTPError as error:
        assert error.code == 403
    assert fetch(base + '/install.sh', hashlib.sha256(installer).hexdigest()) == installer
    try:
        fetch(base + '/forbidden')
        raise AssertionError('HTTP 403 was accepted')
    except urllib.error.HTTPError as error:
        assert error.code == 403
    for path, digest in (('/install.sh', '0' * 64), ('/empty', None)):
        try:
            fetch(base + path, digest)
            raise AssertionError(f'Bad payload accepted: {path}')
        except ValueError:
            pass
finally:
    server.shutdown()
    server.server_close()
    thread.join()
print('PASS Web fetch User-Agent, HTTP 403 and digest checks')
