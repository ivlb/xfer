#!/usr/bin/env python3
"""Local-only Kodo multipart fixture; runs the real CLI and PATH qshell, no cloud writes."""
import base64
import hashlib
import http.server
import json
import os
from pathlib import Path
import shutil
import signal
import socket
import shlex
import subprocess
import sys
import threading
import time
import uuid
import urllib.parse
import urllib.request
import email
import email.policy


class Fixture(http.server.ThreadingHTTPServer):
    daemon_threads = True

    def __init__(self, root):
        super().__init__(("127.0.0.1", 0), Handler)
        self.root = root
        self.events = []
        self.sessions = {}
        self.objects = {}
        self.mode = "ok"
        self.confirmed = 0
        self.lock = threading.Lock()
        self.allow_overwrite = False

    def handle_error(self, request, address):
        if isinstance(sys.exception(), (BrokenPipeError, ConnectionResetError)):
            return
        super().handle_error(request, address)


class Handler(http.server.BaseHTTPRequestHandler):
    def log_message(self, *_):
        pass

    def answer(self, status, data):
        body = json.dumps(data).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("X-Reqid", "local-fixture-only")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def read_body(self):
        if self.headers.get("Transfer-Encoding", "").lower() != "chunked":
            return self.rfile.read(int(self.headers.get("Content-Length", "0")))
        chunks = []
        while True:
            size = int(self.rfile.readline().split(b";", 1)[0], 16)
            if size == 0:
                while self.rfile.readline().strip():
                    pass
                return b"".join(chunks)
            chunks.append(self.rfile.read(size))
            assert self.rfile.read(2) == b"\r\n"

    def do_GET(self):
        path = urllib.parse.urlsplit(self.path).path
        if path.endswith("/query"):
            self.server.events.append({"method": "GET", "path": path})
            endpoint = "127.0.0.1:" + str(self.server.server_port)
            domains = {"domains": [endpoint]}
            return self.answer(200, {"hosts": [{"region": "z0", "ttl": 3600,
                "up": domains, "io": domains, "rs": domains, "rsf": domains,
                "api": domains, "uc": domains}]})
        key = self.path.removeprefix("/download/")
        payload = self.server.objects.get(key)
        if payload is None:
            return self.answer(404, {"error": "not found"})
        self.send_response(200)
        self.send_header("Content-Length", str(payload.stat().st_size))
        self.end_headers()
        with payload.open("rb") as stream:
            shutil.copyfileobj(stream, self.wfile)

    def do_POST(self):
        self.path = urllib.parse.urlsplit(self.path).path
        srv = self.server
        body = self.read_body()
        parts = self.path.split("/")
        with srv.lock:
            srv.events.append({"method": "POST", "path": self.path, "mode": srv.mode})
        if srv.mode == "permanent":
            return self.answer(401, {"error": "bad token"})
        if srv.mode in ("offline", "retry"):
            return self.answer(503, {"error": "temporarily unavailable"})
        if "multipart/form-data" in self.headers.get("Content-Type", ""):
            message = email.message_from_bytes(("Content-Type: " + self.headers["Content-Type"] + "\r\nMIME-Version: 1.0\r\n\r\n").encode() + body, policy=email.policy.default)
            fields = {part.get_param("name", header="content-disposition"): part.get_payload(decode=True)
                      for part in message.iter_parts()}
            policy = json.loads(base64.urlsafe_b64decode(fields["token"].decode().split(":")[-1] + "=="))
            assert policy["scope"] == "fixture" and policy["insertOnly"] == 1
            key = fields["key"].decode()
            if key in srv.objects:
                return self.answer(614, {"error": "file exists"})
            target = srv.root / ("object-" + uuid.uuid4().hex)
            target.write_bytes(fields["file"])
            srv.objects[key] = target
            return self.answer(200, {"key": key, "hash": "fixture-etag"})
        if self.path.endswith("/uploads"):
            sid = uuid.uuid4().hex
            key = base64.urlsafe_b64decode(parts[-2] + "==").decode()
            token = self.headers["Authorization"].removeprefix("UpToken ").split(":")
            policy = json.loads(base64.urlsafe_b64decode(token[-1] + "=="))
            assert policy["scope"] == "fixture" or policy["scope"] == "fixture:" + key
            if srv.allow_overwrite:
                assert policy["scope"] == "fixture:" + key and policy.get("insertOnly", 0) == 0
            else:
                assert policy.get("insertOnly") == 1, "default upload lost insert-only protection"
            srv.sessions[sid] = {"key": key, "parts": {}, "insert_only": policy.get("insertOnly", 0)}
            return self.answer(200, {"uploadId": sid, "expireAt": int(time.time()) + 86400})
        if len(parts) >= 2 and parts[-2] == "uploads":
            session = srv.sessions[parts[-1]]
            key = session["key"]
            if key in srv.objects and session["insert_only"]:
                return self.answer(614, {"error": "file exists"})
            target = srv.root / ("object-" + uuid.uuid4().hex)
            with target.open("wb") as dest:
                for part in json.loads(body)["parts"]:
                    with session["parts"][part["partNumber"]].open("rb") as src:
                        shutil.copyfileobj(src, dest)
            srv.objects[key] = target
            return self.answer(200, {"key": key, "hash": "fixture-etag"})
        return self.answer(404, {"error": "unknown fixture route"})

    def do_PUT(self):
        self.path = urllib.parse.urlsplit(self.path).path
        srv = self.server
        parts = self.path.split("/")
        sid, number = parts[-2], int(parts[-1])
        body = self.read_body()
        with srv.lock:
            srv.events.append({"method": "PUT", "session": sid, "part": number,
                               "bytes": len(body), "mode": srv.mode})
            mode = srv.mode
            if mode == "hold" and srv.confirmed >= 5:
                srv.lock.release()
                try:
                    while srv.mode == "hold":
                        time.sleep(0.05)
                finally:
                    srv.lock.acquire()
                mode = srv.mode
            if mode == "cut" and srv.confirmed >= 5:
                srv.mode = "offline"
                mode = "offline"
            if mode in ("offline", "retry"):
                self.connection.shutdown(socket.SHUT_RDWR)
                self.connection.close()
                return
            if mode == "permanent":
                return self.answer(401, {"error": "bad token"})
            if mode == "expired":
                return self.answer(701, {"error": "upload context expired"})
            target = srv.root / (sid + "-" + str(number))
            target.write_bytes(body)
            srv.sessions[sid]["parts"][number] = target
            srv.confirmed += 1
            srv.events.append({"confirmed": number, "session": sid})
        time.sleep(0.04)
        self.answer(200, {"etag": hashlib.md5(body).hexdigest(), "md5": hashlib.md5(body).hexdigest()})


def setup(root):
    root.mkdir(parents=True, exist_ok=True)
    os.chmod(root, 0o700)
    srv = Fixture(root)
    threading.Thread(target=srv.serve_forever, daemon=True).start()
    endpoint = "127.0.0.1:" + str(srv.server_port)
    config = root / "qshell-fixture.json"
    config.write_text(json.dumps({"use_https": False, "hosts": {
        k: [endpoint] for k in ("up", "rs", "rsf", "io", "api", "uc")}}))
    qshell = os.environ.get("XFER_TEST_QSHELL") or shutil.which("qshell")
    if not qshell:
        raise RuntimeError("a real qshell executable is required for this local fixture")
    wrapper = root / "qshell"
    wrapper.write_text('#!/bin/sh\nfor op in "$@"; do case "$op" in rput|fput|qupload2) echo "$op" >> ' + shlex.quote(str(root / "operations.txt")) + ';; esac; done\nexport HTTP_PROXY=http://' + endpoint + '\nexport HTTPS_PROXY=http://' + endpoint + '\nexport NO_PROXY=127.0.0.1,localhost\nexec ' + shlex.quote(qshell) + ' --config=' + shlex.quote(str(config)) + ' "$@"\n')
    wrapper.chmod(0o700)
    return srv, wrapper


def sha(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def checkpoints(home):
    found = []
    for path in (home / "workflow/uploads").rglob("*"):
        if path.is_file() and len(path.name) == 40:
            try:
                data = json.loads(path.read_text())
                if data.get("i") and data.get("c"):
                    found.append({"path": str(path), "data": data})
            except (ValueError, UnicodeDecodeError):
                pass
    return found


def suite(binary, root):
    srv, wrapper = setup(root)
    binary = str(Path(binary).resolve())
    name = "xfer-resume-" + uuid.uuid4().hex + ".bin"
    source = root / name
    with source.open("wb") as stream:
        for _ in range(75):
            stream.write(os.urandom(4 * 1024 * 1024))
    digest = sha(source)
    home = root / "home"
    home.mkdir()
    config = {"provider": "qiniu", "accessKey": "fixture-ak", "secretKey": "fixture-sk",
              "bucket": "fixture", "prefix": "xfer-fixture-" + uuid.uuid4().hex}
    cfg = home / "workflow.json"
    cfg.write_text(json.dumps(config))
    cfg.chmod(0o600)
    env = dict(os.environ, XFER_HOME=str(home), XFER_QSHELL=str(wrapper), THREAD_COUNT="1")
    env.pop("OVERWRITE", None)
    env.pop("XFER_UPLOAD_IMAGE_SOURCE", None)
    env.pop("DELETE_LOCAL_AFTER_UPLOAD", None)
    report = {"kind": "local HTTP fixture, real normal Xfer CLI and actual modified PATH qshell",
              "source_size": source.stat().st_size, "source_sha256": digest, "runs": []}

    def start(label, src=source, prefix=None):
        args = [binary, "upload", "./" + src.name]
        if prefix:
            args.append(prefix)
        return subprocess.Popen(args, cwd=src.parent, env=env,
                                stdout=subprocess.PIPE, stderr=subprocess.STDOUT)

    def finish(proc, label, timeout=100):
        output = proc.communicate(timeout=timeout)[0]
        (root / (label + ".txt")).write_bytes(output)
        report["runs"].append({"label": label, "exit": proc.returncode})
        return proc.returncode, output.decode(errors="replace")

    def opcount():
        path = root / "operations.txt"
        return len(path.read_text().splitlines()) if path.exists() else 0

    def descendants(pid):
        rows = subprocess.check_output(["ps", "-axo", "pid=,ppid="], text=True)
        pairs = [tuple(map(int, row.split())) for row in rows.splitlines() if row.strip()]
        result, parents = set(), {pid}
        while parents:
            children = {child for child, parent in pairs if parent in parents} - result
            result.update(children)
            parents = children
        return result

    def alive(pid):
        try:
            os.kill(pid, 0)
            return True
        except ProcessLookupError:
            return False

    def wait_for(condition, seconds=30):
        until = time.monotonic() + seconds
        while time.monotonic() < until:
            if condition():
                return
            time.sleep(0.05)
        raise AssertionError("fixture condition timed out")

    def save():
        report["events"] = srv.events
        (root / "report.json").write_text(json.dumps(report, indent=2))

    try:
        srv.mode, srv.confirmed = "cut", 0
        before = opcount()
        code, output = finish(start("disconnect"), "disconnect")
        assert code != 0 and "上传完成" not in output, (code, output)
        records = checkpoints(home)
        assert records, "no durable SDK checkpoints after interrupted upload"
        assert opcount() - before == 3, "temporary failure did not stop at three attempts"
        record = records[0]["data"]
        prior = {part["p"] for part in record["c"]}
        report["disconnect"] = {"record": record, "confirmed_parts": sorted(prior),
                                "qshell_attempts": opcount() - before}
        boundary = len(srv.events)
        srv.mode = "ok"
        code, output = finish(start("restart"), "restart")
        assert code == 0 and "上传完成" in output, (code, output)
        resumed = srv.events[boundary:]
        puts = [event for event in resumed if event.get("method") == "PUT"]
        assert puts and all(event["session"] == record["i"] for event in puts), "resume created another upload ID"
        assert not prior.intersection(event["part"] for event in puts), "confirmed parts were resent"
        key = config["prefix"] + "/files/" + name
        downloaded = root / "downloaded.bin"
        with urllib.request.urlopen("http://127.0.0.1:" + str(srv.server_port) + "/download/" + key) as response:
            with downloaded.open("wb") as target:
                shutil.copyfileobj(response, target)
        assert downloaded.stat().st_size == source.stat().st_size and sha(downloaded) == digest
        assert not checkpoints(home), "successful upload retained SDK state"
        report["resume"] = {"skipped_confirmed_parts": sorted(prior), "put_parts": [e["part"] for e in puts],
                            "download_size": downloaded.stat().st_size, "download_sha256": sha(downloaded),
                            "private_fixture_key": key}
        # The original source is never deleted; a repeated default upload cannot overwrite.
        before_hash = sha(srv.objects[key])
        before = opcount()
        code, output = finish(start("overwrite-protection"), "overwrite-protection")
        assert code != 0 and opcount() - before == 1 and sha(srv.objects[key]) == before_hash

        # Use the same 300 MiB random source for cancellation/concurrency and preserve valid parts.
        srv.mode, srv.confirmed = "hold", 0
        prefix = config["prefix"] + "/cancel"
        mutable_dir = root / "mutable-source"
        mutable_dir.mkdir()
        mutable = mutable_dir / name
        shutil.copy2(source, mutable)
        before = opcount()
        sessions_before_cancel = set(srv.sessions)
        proc = start("cancel", src=mutable, prefix=prefix)
        wait_for(lambda: srv.confirmed >= 5 and bool(checkpoints(home)))
        # Same destination from another source directory must fail before a qshell upload starts.
        duplicate = root / "other-source"
        duplicate.mkdir()
        duplicate_source = duplicate / name
        os.link(mutable, duplicate_source)
        code, _ = finish(start("concurrent-same-key", src=duplicate_source, prefix=prefix), "concurrent-same-key")
        assert code != 0 and opcount() - before == 1, "destination lock allowed a concurrent writer"
        cancel_sessions = set(srv.sessions) - sessions_before_cancel
        record_before_cancel = [record for record in checkpoints(home) if record["data"]["i"] in cancel_sessions]
        assert len(cancel_sessions) == 1 and len(record_before_cancel) == 1
        # Require a heartbeat while confirmed bytes are available, before any object success.
        time.sleep(5.2)
        child_pids = descendants(proc.pid)
        assert child_pids, "cancel test did not observe a real child process"
        stamp = time.monotonic()
        proc.send_signal(signal.SIGINT)
        code, output = finish(proc, "cancel", timeout=5)
        assert code == 130 and "上传完成" not in output
        assert "已确认分片" in output and "100.0%" not in output, output
        record_after_cancel = [record for record in checkpoints(home) if record["data"]["i"] in cancel_sessions]
        assert opcount() - before == 1 and len(record_after_cancel) == 1, "cancel retried or removed this upload checkpoint"
        assert {part["p"] for part in record_before_cancel[0]["data"]["c"]}.issubset(
            {part["p"] for part in record_after_cancel[0]["data"]["c"]})
        wait_for(lambda: not any(alive(pid) for pid in child_pids), seconds=5)
        report["cancel"] = {"elapsed_seconds": time.monotonic() - stamp,
                            "confirmed_checkpoint_count": len(record_before_cancel), "attempts": opcount() - before,
                            "checkpoint_before": record_before_cancel[0]["data"],
                            "checkpoint_after": record_after_cancel[0]["data"],
                            "observed_child_pids": sorted(child_pids), "surviving_children": 0}
        srv.mode = "ok"

        # Account configuration and source identity are independent from basename/content.
        for label, src, change_secret in [("changed-config", mutable, True),
                                           ("changed-origin", duplicate_source, False)]:
            sessions_before = set(srv.sessions)
            if change_secret:
                config["secretKey"] = "fixture-other-secret"
                cfg.write_text(json.dumps(config))
            srv.mode, srv.confirmed = "cut", 0
            code, _ = finish(start(label, src=src, prefix=prefix), label)
            assert code != 0 and set(srv.sessions) - sessions_before
            if change_secret:
                config["secretKey"] = "fixture-sk"
                cfg.write_text(json.dumps(config))
            report[label] = {"new_session": True}

        # A server-invalidated upload ID must not be restored from the retained backup.
        srv.mode = "expired"
        before = opcount()
        code, _ = finish(start("expired-session", src=mutable, prefix=prefix), "expired-session")
        assert code != 0 and opcount() - before == 1
        sessions_before = set(srv.sessions)
        srv.mode, srv.confirmed = "cut", 0
        code, _ = finish(start("expired-session-restart", src=mutable, prefix=prefix), "expired-session-restart")
        assert code != 0 and set(srv.sessions) - sessions_before
        report["expired_session"] = {"fresh_session_on_next_command": True, "invalid_session_not_retried": True}

        # Same path, basename, size and mtime but changed bytes must start a distinct upload session.
        prior_sessions = set(srv.sessions)
        stat = mutable.stat()
        with mutable.open("r+b") as stream:
            stream.write(os.urandom(1024))
        os.utime(mutable, ns=(stat.st_atime_ns, stat.st_mtime_ns))
        srv.mode, srv.confirmed = "cut", 0
        code, _ = finish(start("changed-source", src=mutable, prefix=prefix), "changed-source")
        assert code != 0
        new_sessions = set(srv.sessions) - prior_sessions
        assert new_sessions and len(checkpoints(home)) >= 2, "source change reused old checkpoint"
        report["source_changed"] = {"same_size": mutable.stat().st_size == stat.st_size,
                                     "same_mtime": mutable.stat().st_mtime_ns == stat.st_mtime_ns,
                                     "new_sessions": len(new_sessions)}

        srv.mode = "permanent"
        before = opcount()
        code, output = finish(start("permanent", prefix=config["prefix"] + "/permanent"), "permanent")
        assert code != 0 and opcount() - before == 1 and "重试" not in output
        report["permanent"] = {"attempts": opcount() - before}

        # Independent destinations can run concurrently without sharing an account or checkpoint.
        parallel_dir = root / "parallel"
        parallel_dir.mkdir()
        parallel_source = parallel_dir / "same-basename.bin"
        parallel_source.write_bytes(os.urandom(12 * 1024 * 1024))
        boundary = set(srv.sessions)
        srv.mode, srv.confirmed = "hold", 5
        first = start("parallel-a", src=parallel_source, prefix=config["prefix"] + "/parallel-a")
        second = start("parallel-b", src=parallel_source, prefix=config["prefix"] + "/parallel-b")
        wait_for(lambda: len(set(srv.sessions) - boundary) == 2)
        for label, proc in [("parallel-a", first), ("parallel-b", second)]:
            child_pids = descendants(proc.pid)
            proc.send_signal(signal.SIGINT)
            code, _ = finish(proc, label, timeout=5)
            assert code == 130
            wait_for(lambda: not any(alive(pid) for pid in child_pids), seconds=5)
        srv.mode = "ok"
        report["independent_concurrency"] = {"distinct_sessions": 2, "surviving_children": 0}

        # Directory receipt: an already completed file is not retried when a later file failed.
        directory = root / "directory"
        directory.mkdir()
        for item in ("a.bin", "b.bin"):
            (directory / item).write_bytes(os.urandom(8 * 1024 * 1024))
        srv.mode, srv.confirmed = "cut", 3
        # First file has two parts, second file is cut immediately after initialization.
        code, _ = finish(start("directory-fail", src=directory, prefix=config["prefix"] + "/directory"), "directory-fail")
        assert code != 0
        first_key = config["prefix"] + "/directory/a.bin"
        assert first_key in srv.objects, "first directory member did not complete"
        boundary = len(srv.events)
        srv.mode = "ok"
        code, _ = finish(start("directory-restart", src=directory, prefix=config["prefix"] + "/directory"), "directory-restart")
        assert code == 0
        encoded_first = base64.urlsafe_b64encode(first_key.encode()).decode().rstrip("=")
        assert not any(encoded_first in event.get("path", "") for event in srv.events[boundary:])
        for item in ("a.bin", "b.bin"):
            assert sha(directory / item) == sha(srv.objects[config["prefix"] + "/directory/" + item])
        report["directory_resume"] = {"completed_member_reuploaded": False, "sha256_matches": 2}

        srv.allow_overwrite = True
        env["OVERWRITE"] = "1"
        code, _ = finish(start("explicit-overwrite", src=directory, prefix=config["prefix"] + "/directory"), "explicit-overwrite")
        assert code == 0
        env.pop("OVERWRITE")
        srv.allow_overwrite = False
        report["explicit_overwrite"] = {"exact_key_scope_only": True, "opt_in_required": True}

        small = root / ("small-" + uuid.uuid4().hex + ".bin")
        small.write_bytes(os.urandom(8192))
        code, _ = finish(start("small-form", src=small), "small-form")
        assert code == 0 and sha(small) == sha(srv.objects[config["prefix"] + "/files/" + small.name])
        report["small_form"] = {"sha256_match": True, "bytes": small.stat().st_size}
        exact_prefix = config["prefix"] + "/exact//"
        code, _ = finish(start("exact-prefix", src=small, prefix=exact_prefix), "exact-prefix")
        assert code == 0 and exact_prefix + small.name in srv.objects
        report["exact_prefix"] = {"repeated_trailing_slashes_preserved": True}

        # Cancel during the wrapper's first backoff, before any second attempt.
        srv.mode = "retry"
        before = opcount()
        proc = start("cancel-backoff", prefix=config["prefix"] + "/backoff")
        captured = []
        def reader():
            for line in iter(proc.stdout.readline, b""):
                captured.append(line)
        thread = threading.Thread(target=reader, daemon=True)
        thread.start()
        wait_for(lambda: any("后重试" in line.decode(errors="replace") for line in captured))
        proc.send_signal(signal.SIGINT)
        proc.wait(timeout=5)
        thread.join(timeout=2)
        (root / "cancel-backoff.txt").write_bytes(b"".join(captured))
        report["runs"].append({"label": "cancel-backoff", "exit": proc.returncode})
        assert proc.returncode == 130 and opcount() - before == 1
        report["cancel_backoff"] = {"attempts": opcount() - before}
        report["passed"] = True
        print(json.dumps({"passed": True, "size": report["source_size"], "confirmed_parts_skipped": len(prior),
                          "download_sha256_match": True, "runs": report["runs"]}))
    finally:
        srv.mode = "stop"
        save()
        srv.shutdown()


def main():
    if sys.argv[1] == "suite":
        return suite(sys.argv[2], Path(sys.argv[3]).resolve())
    root = Path(sys.argv[2]).resolve()
    srv, wrapper = setup(root)
    # A probe of the installed modified binary's actual recorder identity.
    src = root / "identity-a"
    src.mkdir(exist_ok=True)
    (src / "probe.bin").write_bytes(os.urandom(12 * 1024 * 1024))
    env = dict(os.environ, XFER_QSHELL=str(wrapper))
    work = root / "identity-work"
    work.mkdir(exist_ok=True)
    def qrun(args):
        return subprocess.run([str(wrapper), "--local"] + args, cwd=work,
                              stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=100)
    assert qrun(["account", "-w", "fixture-ak", "fixture-sk", "fixture"]).returncode == 0
    srv.mode = "cut"
    srv.confirmed = 0
    # One worker makes confirmed-before-cut evidence unambiguous.
    args = ["qupload2", "--src-dir=" + str(src), "--bucket=fixture", "--worker-count=1",
            "--key-prefix=identity/", "--rescan-local"]
    # 12 MiB has only three parts: cut after one.
    srv.confirmed = 4
    result = qrun(args)
    (root / "identity-output-private.txt").write_bytes(result.stdout)
    baseline_events = list(srv.events)
    srv.events.clear()
    srv.mode, srv.confirmed = "cut", 4
    rput_args = ["rput", "fixture", "identity/rput-probe.bin", str(src / "probe.bin"), "--worker=1"]
    rput = qrun(rput_args)
    (root / "rput-output-private.txt").write_bytes(rput.stdout)
    records = []
    for path in work.rglob("*"):
        if path.is_file():
            try:
                data = json.loads(path.read_text())
                if isinstance(data, dict) and ("c" in data or "contexts" in data):
                    records.append({"path": str(path.relative_to(work)), "data": data})
            except (ValueError, UnicodeDecodeError):
                pass
    assert result.returncode != 0 and rput.returncode != 0 and records
    other = root / "identity-b"
    other.mkdir()
    shutil.copy2(src / "probe.bin", other / "probe.bin")
    batch_b = qrun([arg.replace(str(src), str(other)) for arg in args])
    jobs = sorted(path.name for path in (work / "users/fixture/qupload2").iterdir() if path.is_dir())
    assert len(jobs) == 2, "changed src-dir did not create a distinct batch job"
    srv.mode, srv.confirmed = "cut", 4
    rput_b = qrun([arg.replace(str(src), str(other)) for arg in rput_args])
    rput_record_paths = [str(path.relative_to(work)) for path in (work / "users/fixture/rput/fixture/v2").iterdir() if len(path.name) == 40]
    assert len(rput_record_paths) == 2, "changed file path reused the same SDK recorder"
    boundary = len(srv.events)
    srv.mode = "ok"
    recovered = qrun(rput_args)
    restored_puts = [event for event in srv.events[boundary:] if event.get("method") == "PUT"]
    assert recovered.returncode == 0
    old = records[0]["data"]
    assert all(event["session"] == old["i"] and event["part"] not in {p["p"] for p in old["c"]} for event in restored_puts)
    (root / "identity.json").write_text(json.dumps({"batch_exit": result.returncode,
        "batch_events": baseline_events, "rput_exit": rput.returncode,
        "records": records, "events": srv.events, "different_src_dir_jobs": jobs,
        "batch_b_exit": batch_b.returncode, "rput_b_exit": rput_b.returncode,
        "different_source_sdk_records": rput_record_paths, "same_source_recovery_exit": recovered.returncode}, indent=2))
    print(json.dumps({"identity_exit": result.returncode, "record_count": len(records),
                      "http_events": len(srv.events)}))
    srv.shutdown()


if __name__ == "__main__":
    main()
