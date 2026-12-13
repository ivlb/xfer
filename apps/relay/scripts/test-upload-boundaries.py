#!/usr/bin/env python3
"""Normal-CLI loopback regressions for file concurrency and snapshot input boundaries."""
import importlib.util
import json
import os
from pathlib import Path
import signal
import subprocess
import sys
import threading
import time

spec = importlib.util.spec_from_file_location("upload_fixture", Path(__file__).with_name("test-upload-resume.py"))
fixture = importlib.util.module_from_spec(spec)
spec.loader.exec_module(fixture)


def main():
    binary, root = str(Path(sys.argv[1]).resolve()), Path(sys.argv[2]).resolve()
    srv, tool = fixture.setup(root / "server")
    home = root / "state"
    home.mkdir()
    cfg = {"provider": "qiniu", "accessKey": "boundary-ak", "secretKey": "boundary-sk",
           "bucket": "fixture", "prefix": "boundary-fixture"}

    def config(dest):
        dest.mkdir(parents=True, exist_ok=True)
        path = dest / "workflow.json"
        path.write_text(json.dumps(cfg))
        path.chmod(0o600)

    config(home)
    env = dict(os.environ, XFER_HOME=str(home), XFER_QSHELL=str(tool), THREAD_COUNT="4")
    for name in ("OVERWRITE", "XFER_UPLOAD_CHILD", "XFER_UPLOAD_IMAGE_SOURCE", "DELETE_LOCAL_AFTER_UPLOAD"):
        env.pop(name, None)
    report = {"runs": [], "kind": "loopback fixture using actual normal CLI and selected real qshell"}

    def start(source, prefix, local_env=None):
        return subprocess.Popen([binary, "upload", str(source), prefix], env=local_env or env,
                                stdout=subprocess.PIPE, stderr=subprocess.STDOUT)

    def finish(proc, label, expected, timeout=30):
        output = proc.communicate(timeout=timeout)[0]
        (root / (label + ".txt")).write_bytes(output)
        report["runs"].append({"label": label, "exit": proc.returncode})
        assert proc.returncode == expected, (label, proc.returncode, output.decode(errors="replace"))
        return output

    def wait(condition, seconds=10):
        until = time.monotonic() + seconds
        while time.monotonic() < until:
            if condition():
                return
            time.sleep(0.005)
        raise AssertionError("condition timed out")

    def children(pid):
        pairs = [tuple(map(int, line.split())) for line in subprocess.check_output(
            ["ps", "-axo", "pid=,ppid="], text=True).splitlines() if line.strip()]
        found, parents = set(), {pid}
        while parents:
            parents = {child for child, parent in pairs if parent in parents} - found
            found.update(parents)
        return found

    def alive(pid):
        try:
            os.kill(pid, 0)
            return True
        except ProcessLookupError:
            return False

    active = {"form": 0, "form_peak": 0, "put": 0, "put_peak": 0}
    mutex = threading.Lock()
    original_post, original_put = fixture.Handler.do_POST, fixture.Handler.do_PUT

    def measured(self, kind, original):
        with mutex:
            active[kind] += 1
            active[kind + "_peak"] = max(active[kind + "_peak"], active[kind])
        try:
            time.sleep(0.15)
            return original(self)
        finally:
            with mutex:
                active[kind] -= 1

    def post(self):
        if "multipart/form-data" in self.headers.get("Content-Type", ""):
            return measured(self, "form", original_post)
        return original_post(self)

    fixture.Handler.do_POST = post
    fixture.Handler.do_PUT = lambda self: measured(self, "put", original_put)
    running = []
    try:
        source = root / "files"
        source.mkdir()
        for index in range(12):
            (source / (str(index).zfill(2) + ".bin")).write_bytes(os.urandom(8192))
        for label, count in [("concurrency-four", "4"), ("concurrency-one", "1"), ("concurrency-default", None)]:
            local_env = dict(env)
            if count is None:
                local_env.pop("THREAD_COUNT")
            else:
                local_env["THREAD_COUNT"] = count
            active["form_peak"] = 0
            finish(start(source, label, local_env), label, 0)
            expected_peak = int(count or "4")
            assert active["form_peak"] == expected_peak, (label, active)
            assert {key for key in srv.objects if key.startswith(label + "/")} == {label + "/" + p.name for p in source.iterdir()}
            for path in source.iterdir():
                assert fixture.sha(path) == fixture.sha(srv.objects[label + "/" + path.name])
            report[label] = {"peak_file_uploads": active["form_peak"], "sha256_matches": 12}

        large = root / "large"
        large.mkdir()
        for name in ("a.bin", "b.bin"):
            (large / name).write_bytes(os.urandom(24 * 1024 * 1024))
        active["put_peak"] = 0
        finish(start(large / "a.bin", "default-parts"), "default-parts", 0)
        assert active["put_peak"] == 3, active
        report["default_parts"] = {"peak_part_requests": 3, "THREAD_COUNT": 4}

        # Two members of one directory keep independent recorder keys under the same bounded pool.
        srv.mode, srv.confirmed = "hold", 0
        sessions_before = set(srv.sessions)
        proc = start(large, "parallel-cancel")
        running.append(proc)
        wait(lambda: len(set(srv.sessions) - sessions_before) == 2 and len(fixture.checkpoints(home)) == 2)
        records = fixture.checkpoints(home)
        assert len({record["data"]["i"] for record in records}) == 2
        pids = children(proc.pid)
        assert len(pids) >= 2
        proc.send_signal(signal.SIGINT)
        finish(proc, "parallel-cancel", 130, timeout=5)
        wait(lambda: not any(alive(pid) for pid in pids), 5)
        retained = fixture.checkpoints(home)
        assert {record["data"]["i"] for record in retained} == {record["data"]["i"] for record in records}
        report["parallel_cancel"] = {"independent_checkpoints": 2, "children_remaining": 0, "exit": 130}
        srv.mode = "ok"
        finish(start(large, "parallel-cancel"), "parallel-restart", 0)
        for path in large.iterdir():
            assert fixture.sha(path) == fixture.sha(srv.objects["parallel-cancel/" + path.name])

        boundary = len(srv.events)
        for label, linked in [("fifo", False), ("fifo-symlink", True)]:
            directory = root / label
            directory.mkdir()
            pipe = root / (label + ".pipe")
            os.mkfifo(pipe, 0o600)
            if linked:
                (directory / "input").symlink_to(pipe)
            else:
                pipe.rename(directory / "input")
            started = time.monotonic()
            finish(start(directory, label), label, 1, timeout=2)
            report[label] = {"rejected_seconds": time.monotonic() - started, "upload_requests": 0}
        assert len(srv.events) == boundary

        # Cancellation during regular-file preparation cleans its own partial snapshot and starts no upload.
        preparation = root / "prepare-source"
        preparation.mkdir()
        sparse = preparation / "large.bin"
        with sparse.open("wb") as stream:
            stream.truncate(8 * 1024**3)
        proc = start(preparation, "prepare-cancel")
        running.append(proc)
        wait(lambda: any(path.stat().st_size > 0 for path in (home / "workflow/uploads").glob(".prepare-*/payload/large.bin")))
        started = time.monotonic()
        proc.send_signal(signal.SIGINT)
        finish(proc, "prepare-cancel", 130, timeout=2)
        assert len(srv.events) == boundary and not list((home / "workflow/uploads").glob(".prepare-*"))
        report["prepare_cancel"] = {"exit": 130, "elapsed_seconds": time.monotonic() - started,
                                    "partial_snapshots": 0, "upload_requests": 0}

        nested = root / "nested"
        nested.mkdir()
        (nested / "a.bin").write_bytes(b"only pre-existing input")
        nested_home = nested / "state"
        config(nested_home)
        nested_link, state_link = root / "nested-link", root / "state-link"
        nested_link.symlink_to(nested, target_is_directory=True)
        state_link.symlink_to(nested_home, target_is_directory=True)
        for label, src, data in [("nested-plain", nested, nested_home),
                                 ("nested-source-link", nested_link, nested_home),
                                 ("nested-state-link", nested, state_link),
                                 ("nested-both-links", nested_link, state_link)]:
            finish(start(src, label, dict(env, XFER_HOME=str(data))), label, 1)
            assert not (nested_home / "workflow").exists() and len(srv.events) == boundary
            report[label] = {"created_snapshot": False, "uploaded_objects": 0}

        alias = root / "NESTED"
        if alias.exists() and alias.samefile(nested):
            report["case_alias_identity"] = {
                "samefile": True,
                "source_dev_inode": [nested.stat().st_dev, nested.stat().st_ino],
                "alias_dev_inode": [alias.stat().st_dev, alias.stat().st_ino],
            }
            for label, src, data in [("nested-case-source", alias, nested_home),
                                     ("nested-case-state", nested, alias / "state"),
                                     ("nested-case-both", alias, alias / "state")]:
                finish(start(src, label, dict(env, XFER_HOME=str(data))), label, 1)
                assert not (nested_home / "workflow").exists() and len(srv.events) == boundary
                report[label] = {"created_snapshot": False, "uploaded_objects": 0}
        else:
            report["case_alias_identity"] = {"samefile": False, "reason": "no case alias on this filesystem"}

        config(nested)
        for label, src in [("nested-equal", nested), ("nested-case-equal", alias if alias.exists() else nested)]:
            finish(start(src, label, dict(env, XFER_HOME=str(nested))), label, 1)
            assert not (nested / "workflow").exists() and len(srv.events) == boundary
            report[label] = {"created_snapshot": False, "uploaded_objects": 0}

        workflow = nested_home / "workflow"
        workflow.mkdir()
        finish(start(workflow, "nested-upload-root", dict(env, XFER_HOME=str(nested_home))), "nested-upload-root", 1)
        assert not (workflow / "uploads").exists() and len(srv.events) == boundary
        report["nested-upload-root"] = {"created_snapshot": False, "uploaded_objects": 0}
        if report["case_alias_identity"]["samefile"]:
            finish(start(alias / "state/workflow", "nested-case-upload-root", dict(env, XFER_HOME=str(nested_home))), "nested-case-upload-root", 1)
            assert not (workflow / "uploads").exists() and len(srv.events) == boundary
            report["nested-case-upload-root"] = {"created_snapshot": False, "uploaded_objects": 0}

        # A sibling whose name merely starts with the source name is not a contained data root.
        adjacent = root / "SAFE-SOURCE-state"
        config(adjacent)
        safe = root / "safe-source"
        safe.mkdir()
        (safe / "a.bin").write_bytes(b"ordinary input")
        (safe / "linked.bin").symlink_to(safe / "a.bin")
        safe_link = root / "safe-source-link"
        safe_link.symlink_to(safe, target_is_directory=True)
        finish(start(safe_link, "safe-input", dict(env, XFER_HOME=str(adjacent))), "safe-input", 0)
        keys = sorted(key for key in srv.objects if key.startswith("safe-input/"))
        assert keys == ["safe-input/a.bin", "safe-input/linked.bin"]
        assert all(fixture.sha(srv.objects[key]) == fixture.sha(safe / "a.bin") for key in keys)
        assert not adjacent.samefile(safe)
        report["safe_input_set"] = {"exact_keys": keys, "sha256_matches": 2,
                                    "source_dev_inode": [safe.stat().st_dev, safe.stat().st_ino],
                                    "state_dev_inode": [adjacent.stat().st_dev, adjacent.stat().st_ino],
                                    "samefile": False}
        report["passed"] = True
        print(json.dumps(report))
    finally:
        srv.mode = "stop"
        for proc in running:
            if proc.poll() is None:
                proc.send_signal(signal.SIGINT)
                proc.wait(timeout=5)
        (root / "report.json").write_text(json.dumps(report, indent=2))
        srv.shutdown()


if __name__ == "__main__":
    main()
