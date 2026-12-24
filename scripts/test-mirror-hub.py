#!/usr/bin/env python3
import os
from pathlib import Path
import subprocess
import tempfile


sha = 'a' * 40
digest = 'sha256:' + 'b' * 64
other = 'sha256:' + 'c' * 64
script = Path(__file__).with_name('mirror-hub.sh')

with tempfile.TemporaryDirectory() as directory:
    work = Path(directory)
    docker = work / 'docker'
    docker.write_text(f'''#!/bin/sh
case "$*" in
  login*) cat >/dev/null; exit 0 ;;
  "buildx imagetools inspect "*)
    case "$*" in
      *"hub.vlb.cn/"*)
        if [ ! -e "$MOCK_DIR/created" ]; then
          case "$MOCK_MODE" in
            missing) echo 'ERROR: manifest unknown: manifest unknown' >&2; exit 1 ;;
            missing_ref) echo 'ERROR: hub.vlb.cn/public/vlb/xfer-sync:dev-aaaaaaa: not found' >&2; exit 1 ;;
            unauthorized) echo 'ERROR: unauthorized: manifest unknown' >&2; exit 1 ;;
            mixed) echo 'ERROR: unauthorized: manifest unknown' >&2
                   echo 'ERROR: manifest unknown: manifest unknown' >&2; exit 1 ;;
            network) echo 'ERROR: dial tcp: connection refused' >&2; exit 1 ;;
            exit2_missing) echo 'ERROR: manifest unknown: manifest unknown' >&2; exit 2 ;;
          esac
        fi
        if [ "$MOCK_MODE" = mismatch ]; then
          echo '{{"digest":"{other}"}}'
        else
          echo '{{"digest":"{digest}"}}'
        fi
        exit 0 ;;
    esac ;;
  "buildx imagetools create "*) touch "$MOCK_DIR/created"; exit 0 ;;
esac
exit 2
''')
    docker.chmod(0o755)
    base = dict(os.environ, PATH=f'{work}:{os.environ["PATH"]}', MOCK_DIR=directory,
                SOURCE_SHA=sha, SOURCE_DIGEST=digest, HUB_HOST='hub.vlb.cn',
                HUB_USER='fixture', HUB_PASSWD='fixture',
                GITHUB_STEP_SUMMARY=str(work / 'summary'))
    for mode, expected, created in [('existing', 0, False), ('mismatch', 1, False),
                                    ('missing', 0, True), ('missing_ref', 0, True),
                                    ('unauthorized', 1, False), ('mixed', 1, False),
                                    ('network', 1, False), ('exit2_missing', 1, False)]:
        (work / 'created').unlink(missing_ok=True)
        result = subprocess.run(['bash', str(script)], env=dict(base, MOCK_MODE=mode),
                                capture_output=True, text=True)
        assert result.returncode == expected, (mode, result.stderr)
        assert (work / 'created').exists() == created, mode
    (work / 'created').unlink(missing_ok=True)
    result = subprocess.run(['bash', str(script)], env=dict(base, MOCK_MODE='missing',
                            HUB_HOST='unexpected.example'), capture_output=True, text=True)
    assert result.returncode == 1 and not (work / 'created').exists()
print('PASS Hub mirror digest and hostname guards')
