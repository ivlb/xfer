#!/usr/bin/env sh
set -eu

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' 0
trap 'exit 1' HUP INT TERM
export XFER_INSTALL_DIR="$tmp/bin space" XFER_HOME="$tmp/config"
export XFER_RELEASE_BASE_URL="file://$tmp/releases"
unset XFER_VERSION

go="${GO:-go}"
archive="xfer-$("$go" env GOHOSTOS)-$("$go" env GOHOSTARCH).tar.gz"
installer=apps/web/public/install.sh
destination="$XFER_INSTALL_DIR/xfer"
mkdir -p "$XFER_HOME" "$tmp/build"
printf 'keep\n' > "$XFER_HOME/workflow.json"

pack() {
  dir="$tmp/releases/$1"
  mkdir -p "$dir"
  CGO_ENABLED=0 "$go" build -ldflags "-X github.com/ivlb/xfer/apps/relay/internal/cli.Version=$2" -o "$tmp/build/xfer" ./apps/relay
  tar -czf "$dir/$archive" -C "$tmp/build" xfer
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$dir/$archive" > "$dir/$archive.sha256"
  else
    shasum -a 256 "$dir/$archive" > "$dir/$archive.sha256"
  fi
}

expect_failure() {
  if "$@" > "$tmp/failure" 2>&1; then
    printf 'expected installer failure\n' >&2
    exit 1
  fi
}

pack 0.3.0 0.3.0
pack latest 1.1.0
fixed_version="$(cat VERSION)"
pack "$fixed_version" "$fixed_version"
pack 1.0.0 1.0.0
mkdir -p "$tmp/legacy/apps/relay" "$XFER_INSTALL_DIR"
printf 'module github.com/qiniu-kit/xfer\n\ngo 1.24.0\n' > "$tmp/legacy/go.mod"
printf 'package main\nfunc main() {}\n' > "$tmp/legacy/apps/relay/main.go"
(cd "$tmp/legacy" && CGO_ENABLED=0 "$go" build -o "$destination" ./apps/relay)
XFER_VERSION=0.3.0 sh "$installer" | grep '^updated '
"$destination" version | grep '^xfer 0\.3\.0 '
sh "$installer" --uninstall
test ! -e "$destination"
(cd "$tmp/legacy" && CGO_ENABLED=0 "$go" build -o "$destination" ./apps/relay)
sh "$installer" --uninstall
test ! -e "$destination"
XFER_VERSION=0.3.0 sh "$installer"
XFER_VERSION=latest sh "$installer" | grep '^updated '
"$destination" version | grep '^xfer 1\.1\.0 '
XFER_VERSION=latest sh "$installer" | grep '^already installed '
XFER_VERSION=0.3.0 sh "$installer" | grep '^updated '
"$destination" version | grep '^xfer 0\.3\.0 '

cp "$destination" "$tmp/previous"
mv "$tmp/releases/latest/$archive.sha256" "$tmp/checksum"
expect_failure env XFER_VERSION=latest sh "$installer"
grep 'release checksum not found' "$tmp/failure"
cmp "$tmp/previous" "$destination"
mv "$tmp/checksum" "$tmp/releases/latest/$archive.sha256"
printf 'corrupt' >> "$tmp/releases/latest/$archive"
expect_failure env XFER_VERSION=latest sh "$installer"
grep 'checksum verification failed' "$tmp/failure"
cmp "$tmp/previous" "$destination"
expect_failure env GO=false bash install.sh
cmp "$tmp/previous" "$destination"

GO="$go" bash install.sh | grep '^updated '
bash install.sh --uninstall
sh "$installer" --uninstall
test ! -e "$destination"
XFER_VERSION=0.3.0 sh "$installer" > /dev/null
curl -fsSL "file://$PWD/$installer" | XFER_VERSION="$fixed_version" sh | grep '^updated '
curl -fsSL "file://$PWD/$installer" | sh -s -- --uninstall | grep '^removed '
test ! -e "$destination"
grep -qx keep "$XFER_HOME/workflow.json"

printf '#!/bin/sh\nexit 99\n' > "$destination"
chmod +x "$destination"
cp "$destination" "$tmp/foreign"
expect_failure sh "$installer" --uninstall
expect_failure bash install.sh
cmp "$destination" "$tmp/foreign"
mv "$destination" "$tmp/foreign-original"
ln -s "$tmp/previous" "$destination"
expect_failure sh "$installer" --uninstall
test -L "$destination"
rm "$destination"
pack 9.9.9 0.3.0
expect_failure env XFER_VERSION=9.9.9 sh "$installer"
grep 'does not match requested version' "$tmp/failure"
test ! -e "$destination"
mkdir "$tmp/fake-platform"
printf '#!/bin/sh\ncase "$1" in -s) echo FreeBSD ;; -m) echo x86_64 ;; esac\n' > "$tmp/fake-platform/uname"
chmod +x "$tmp/fake-platform/uname"
expect_failure env PATH="$tmp/fake-platform:$PATH" sh "$installer"
grep 'unsupported operating system' "$tmp/failure"
printf '#!/bin/sh\ncase "$1" in -s) echo Linux ;; -m) echo riscv64 ;; esac\n' > "$tmp/fake-platform/uname"
expect_failure env PATH="$tmp/fake-platform:$PATH" sh "$installer"
grep 'unsupported architecture' "$tmp/failure"
test ! -e "$destination"
path_home="$tmp/path-home"
mkdir -p "$path_home"
env HOME="$path_home" SHELL=/bin/bash XFER_INSTALL_DIR="$path_home/.local/bin" sh "$installer" > "$tmp/path-install"
grep 'PATH saved' "$tmp/path-install"
grep 'This terminal is unchanged' "$tmp/path-install"
grep -Fqx 'export PATH="$HOME/.local/bin:$PATH" # xfer installer' "$path_home/.bashrc"
env HOME="$path_home" SHELL=/bin/bash XFER_INSTALL_DIR="$path_home/.local/bin" sh "$installer" > /dev/null
test "$(wc -l < "$path_home/.bashrc" | tr -d ' ')" = 2
test "$(wc -l < "$path_home/.bash_profile" | tr -d ' ')" = 2
env HOME="$path_home" bash --noprofile --rcfile "$path_home/.bashrc" -ic 'command -v xfer; xfer version' | grep -F "xfer $fixed_version "
env HOME="$path_home" bash -lic 'command -v xfer; xfer version' | grep -F "xfer $fixed_version "
legacy_home="$tmp/legacy-login"
mkdir -p "$legacy_home"
printf '# existing login profile\n' > "$legacy_home/.profile"
env HOME="$legacy_home" SHELL=/bin/bash XFER_INSTALL_DIR="$legacy_home/.local/bin" sh "$installer" > "$tmp/legacy-login.log"
test ! -e "$legacy_home/.bash_profile"
grep -qx '# existing login profile' "$legacy_home/.profile"
env HOME="$legacy_home" bash -lic 'xfer version' | grep -F "xfer $fixed_version "
cp "$path_home/.bashrc" "$tmp/known-profile"
env HOME="$path_home" SHELL=/bin/bash XFER_INSTALL_DIR="$path_home/.local/bin" PATH="$path_home/.local/bin:$PATH" sh "$installer" > "$tmp/path-existing"
grep 'Run: xfer init' "$tmp/path-existing"
cmp "$tmp/known-profile" "$path_home/.bashrc"
mkdir "$tmp/unknown-shell"
env HOME="$tmp/unknown-shell" SHELL=/usr/bin/fish XFER_INSTALL_DIR="$tmp/unknown-shell/.local/bin" sh "$installer" > "$tmp/path-unknown"
grep 'No shell file was changed' "$tmp/path-unknown"
test ! -e "$tmp/unknown-shell/.zshrc"
printf 'PATH existing/missing, persistent new shell, idempotence and unknown shell checks passed\n'
printf 'Installer lifecycle checks passed\n'

# Exercise the rendered installer with a real host archive and its checksum.
mkdir "$tmp/tagged" "$tmp/fake-curl"
cp -R "$tmp/releases/$fixed_version" "$tmp/releases/relay-v$fixed_version"
cp -R "$tmp/releases/$fixed_version" "$tmp/releases/v$fixed_version"
cp -R "$tmp/releases/1.0.0" "$tmp/releases/relay-v1.0.0"
cp -R "$tmp/releases/0.3.0" "$tmp/releases/relay-v0.3.0"
REAL_CURL=$(command -v curl)
export REAL_CURL FIXTURE_RELEASES="$tmp/releases"
cat > "$tmp/fake-curl/curl" <<'MOCK'
#!/bin/sh
set -eu
base=https://git.vlb.cn/hlb/xfer/releases/download/
for arg do
  case "$arg" in
    https://github.com/ivlb/xfer/releases/download/*) base=https://github.com/ivlb/xfer/releases/download/ ;;
  esac
done
if [ "$2" = -D ]; then
  [ "$#" -eq 6 ] && [ "$5" = -o ] || exit 1
  case "$4" in "$base"*) ;; *) exit 1 ;; esac
  exec "$REAL_CURL" "$1" "$2" "$3" "file://$FIXTURE_RELEASES/${4#"$base"}" "$5" "$6"
fi
[ "$#" -eq 4 ] && [ "$3" = -o ] || exit 1
case "$2" in "$base"*) ;; *) exit 1 ;; esac
exec "$REAL_CURL" "$1" "file://$FIXTURE_RELEASES/${2#"$base"}" "$3" "$4"
MOCK
chmod +x "$tmp/fake-curl/curl"
tagged_install() (
  unset XFER_RELEASE_BASE_URL
  export XFER_VERSION="$fixed_version" XFER_PROFILE=gitea
  sh apps/web/scripts/entrypoint.sh --render "$tmp/tagged" "$installer"
  unset XFER_VERSION
  PATH="$tmp/fake-curl:$PATH" sh "$tmp/tagged/install.sh"
  "$destination" version | grep -F "xfer $fixed_version "
)
tagged_install
XFER_RELAY_TAG="v$fixed_version" tagged_install
(
  unset XFER_RELEASE_BASE_URL
  for selected in 0.3.0 relay-v0.3.0 1.0.0 "v$fixed_version"; do
    PATH="$tmp/fake-curl:$PATH" XFER_VERSION="$selected" sh "$tmp/tagged/install.sh"
  done
)
XFER_VERSION=1.0.0 sh "$tmp/tagged/install.sh"
"$destination" version | grep -F 'xfer 1.0.0 '
(
  unset XFER_RELEASE_BASE_URL
  XFER_PROFILE=github sh apps/web/scripts/entrypoint.sh --render "$tmp/tagged" "$installer"
  PATH="$tmp/fake-curl:$PATH" XFER_VERSION=1.0.0 sh "$tmp/tagged/install.sh"
  "$destination" version | grep -F 'xfer 1.0.0 '
)
XFER_VERSION=0.3.0 sh "$tmp/tagged/install.sh"
"$destination" version | grep -F 'xfer 0.3.0 '

# Simulate a slow archive response with and without Content-Length.
mkdir "$tmp/progress-curl"
cat > "$tmp/progress-curl/curl" <<'MOCK'
#!/bin/sh
set -eu
if [ "$2" = -D ]; then
  [ "$#" -eq 6 ] && [ "$5" = -o ] || exit 1
  headers=$3 url=$4 target=$6
else
  [ "$#" -eq 4 ] && [ "$3" = -o ] || exit 1
  headers='' url=$2 target=$4
fi
case "$url" in file://*) source=${url#file://} ;; *) exit 1 ;; esac
if [ -n "$headers" ]; then
  printf 'HTTP/1.1 302 Found\r\nContent-Length: 1\r\n\r\nHTTP/1.1 200 OK\r\n' > "$headers"
  case "$PROGRESS_MODE" in
    known|delayed-success|delayed-fail) printf 'Content-Length: %s\r\n' "$(wc -c < "$source" | tr -d '[:space:]')" >> "$headers" ;;
    invalid) printf 'Content-Length: invalid\r\n' >> "$headers" ;;
  esac
  printf '\r\n' >> "$headers"
  case "$PROGRESS_MODE" in delayed-success|delayed-fail) sleep 3 ;; esac
  if [ "$PROGRESS_MODE" = delayed-fail ]; then
    test ! -s "$target"
    printf 'curl: (16) Error in the HTTP2 framing layer\n' >&2
    exit 16
  fi
  python3 -c 'import sys, time
with open(sys.argv[1], "rb") as source, open(sys.argv[2], "wb") as target:
    while chunk := source.read(262144):
        target.write(chunk)
        target.flush()
        time.sleep(0.12)' "$source" "$target"
else
  cp "$source" "$target"
fi
MOCK
chmod +x "$tmp/progress-curl/curl"
PATH="$tmp/progress-curl:$PATH" PROGRESS_MODE=known XFER_VERSION="$fixed_version" sh "$installer" > "$tmp/progress-out" 2> "$tmp/progress-err"
grep '^updated ' "$tmp/progress-out"
grep -Eq '下载 .*：[1-9][0-9]?%$' "$tmp/progress-err"
grep '100%' "$tmp/progress-err"
PATH="$tmp/progress-curl:$PATH" PROGRESS_MODE=unknown XFER_VERSION=0.3.0 sh "$installer" > "$tmp/progress-out" 2> "$tmp/progress-err"
grep '^updated ' "$tmp/progress-out"
grep -Eq '已收 [0-9]+ 字节' "$tmp/progress-err"
PATH="$tmp/progress-curl:$PATH" PROGRESS_MODE=unknown XFER_VERSION=0.3.0 sh "$installer" > "$tmp/progress-out" 2> "$tmp/progress-err"
grep '^already installed ' "$tmp/progress-out"
grep '已是当前版本' "$tmp/progress-err"
python3 -c 'import sys; data = open(sys.argv[1], "rb").read(); assert b"\r" not in data and b"\x1b" not in data' "$tmp/progress-err"
PATH="$tmp/progress-curl:$PATH" PROGRESS_MODE=invalid XFER_VERSION="$fixed_version" sh "$installer" > "$tmp/progress-out" 2> "$tmp/progress-err"
grep '^updated ' "$tmp/progress-out"
grep -Eq '已收 [0-9]+ 字节' "$tmp/progress-err"
PATH="$tmp/progress-curl:$PATH" PROGRESS_MODE=delayed-success XFER_VERSION=0.3.0 sh "$installer" > "$tmp/progress-out" 2> "$tmp/progress-err"
grep '^updated ' "$tmp/progress-out"
grep '100%' "$tmp/progress-err"
if grep -F 'No such file or directory' "$tmp/progress-err"; then exit 1; fi
cp "$destination" "$tmp/progress-previous"
if PATH="$tmp/progress-curl:$PATH" PROGRESS_MODE=delayed-fail XFER_VERSION="$fixed_version" sh "$installer" > "$tmp/progress-out" 2> "$tmp/progress-err"; then
  printf 'failed delayed download succeeded\n' >&2
  exit 1
else
  test "$?" -eq 1
fi
grep -F 'curl: (16) Error in the HTTP2 framing layer' "$tmp/progress-err"
if grep -F 'No such file or directory' "$tmp/progress-err"; then exit 1; fi
cmp "$tmp/progress-previous" "$destination"
if PATH="$tmp/progress-curl:$PATH" PROGRESS_MODE=known XFER_VERSION=9.8.7 sh "$installer" > "$tmp/progress-out" 2> "$tmp/progress-err"; then
  printf 'missing archive succeeded\n' >&2
  exit 1
else
  test "$?" -eq 1
fi
grep 'release not found' "$tmp/progress-err"
cmp "$tmp/progress-previous" "$destination"
printf 'Known/unknown download progress, update and current-version checks passed\n'
