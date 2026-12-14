#!/usr/bin/env bash
# Tests of scripts/publish.sh against a fake server on this machine.
#
#   ./scripts/publish.test.sh
#
# Stand-ins for ssh, sudo, systemctl, journalctl and `make test`/`make lint`
# run the "server" in a temporary folder. The fake sudo never calls the real
# sudo. The fake server runs a real testgem program on 127.0.0.1:8798.
# It takes about a minute: publish.sh builds the screens and the program in
# most cases.

set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

T=$(mktemp -d /tmp/tgpt.XXXXXX)
export PUBTEST=$T
# Never the .env or the shell settings of the person: each case types the address.
unset PUBLISH_SSH PUBLISH_SITE
export PUBLISH_ENV_FILE=$T/no.env
# A file that opens, in place of the terminal (a test runs with no terminal).
export PUBLISH_TEST_TTY=$T/tty
: >"$T/tty"
mkdir -p "$T/fake" "$T/home" "$T/root/usr/local/bin" "$T/root/var/backups/testgem"
chmod 700 "$T/home"

# ---- Stand-ins -----------------------------------------------------------------

cat >"$T/fake/ssh" <<'EOF'
#!/usr/bin/env bash
# Runs the command on this machine, in the test root, from a closed home folder
# (as a real SSH login starts in the home folder of its user).
while [[ $# -gt 0 ]]; do
  case $1 in
    -o) shift 2 ;;
    -O) exit 0 ;;
    -t|-T|-q) shift ;;
    *) break ;;
  esac
done
shift # the address
echo "ssh $*" >>"$PUBTEST/ssh.log"
cmd="$*"
cd "$PUBTEST/home"
if [[ -n ${FAKE_CORRUPT:-} && $cmd == "cat > "*/testgem ]]; then
  cat >"${cmd#cat > }"; printf x >>"${cmd#cat > }"; exit 0
fi
TESTGEM_TEST_ROOT=$PUBTEST/root exec bash -c "$cmd"
EOF

cat >"$T/fake/sudo" <<'EOF'
#!/usr/bin/env bash
# Never calls the real sudo. Logs each call, and the folder of a user switch.
echo "sudo $*" >>"$PUBTEST/sudo.log"
while [[ $# -gt 0 ]]; do
  case $1 in
    -v) exit 0 ;;
    -u) echo "cwd $PWD" >>"$PUBTEST/sudo-u.log"; shift 2 ;;
    -n) shift ;;
    *) break ;;
  esac
done
exec "$@"
EOF

cat >"$T/fake/systemctl" <<'EOF'
#!/usr/bin/env bash
# The settings of the fake service. A case can change them:
#   FAKE_ENV       the text of "systemctl show -p Environment --value"
#   FAKE_ENVFILES  the text of "systemctl show -p EnvironmentFiles --value"
#   FAKE_WORKDIR   the working folder
#   FAKE_FAIL      the new version does not start
R=$PUBTEST/root
envline=${FAKE_ENV-"TESTGEM_PUBLIC_URL=http://127.0.0.1:8798 TESTGEM_ADDR=127.0.0.1:8798 TESTGEM_DATA_DIR=$R/var/lib/testgem TESTGEM_DATABASE_URL=sqlite:$R/var/lib/testgem/testgem.db"}
alive() { [[ -f $PUBTEST/pid ]] && kill -0 "$(cat "$PUBTEST/pid")" 2>/dev/null; }
case $1 in
  cat) exit 0 ;;
  is-active) if alive; then echo active; else echo inactive; exit 3; fi ;;
  show)
    case $3 in
      Environment) echo "$envline" ;;
      EnvironmentFiles) [[ -n ${FAKE_ENVFILES:-} ]] && echo "$FAKE_ENVFILES" ;;
      WorkingDirectory) echo "${FAKE_WORKDIR:-}" ;;
    esac ;;
  stop|restart)
    if alive; then kill "$(cat "$PUBTEST/pid")"; while alive; do sleep 0.1; done; fi
    rm -f "$PUBTEST/pid"
    [[ $1 == stop || -n ${FAKE_FAIL:-} ]] && exit 0
    mkdir -p "$R/var/lib/testgem"
    # shellcheck disable=SC2086 # a list of NAME=value words
    env TESTGEM_ADDR=127.0.0.1:8798 TESTGEM_DATA_DIR=$R/var/lib/testgem TESTGEM_DATABASE_URL=sqlite:$R/var/lib/testgem/testgem.db setsid "$R/usr/local/bin/testgem" >>"$PUBTEST/testgem.log" 2>&1 </dev/null &
    echo $! >"$PUBTEST/pid" ;;
  *) echo "fake systemctl: $*" >&2; exit 1 ;;
esac
EOF

cat >"$T/fake/journalctl" <<'EOF'
#!/usr/bin/env bash
tail -n 5 "$PUBTEST/testgem.log"
EOF

real_make=$(command -v make)
cat >"$T/fake/make" <<EOF
#!/usr/bin/env bash
case \$1 in
  test|lint) echo "fake make \$1"; [[ \${FAKE_MAKE_FAIL:-} == "\$1" ]] && exit 2; exit 0 ;;
  *) exec "$real_make" "\$@" ;;
esac
EOF

# A backup script as the top of publish.sh describes, with its paths in the test root.
cat >"$T/root/usr/local/bin/testgem-backup" <<'EOF'
#!/bin/sh
set -eu
R=$TESTGEM_TEST_ROOT
D=$R/var/backups/testgem/$(date +%F)
mkdir -p "$D"
if command -v sqlite3 >/dev/null 2>&1; then
  sqlite3 "$R/var/lib/testgem/testgem.db" ".backup '$D/testgem.db'"
else
  cp "$R/var/lib/testgem/testgem.db" "$D/testgem.db"
fi
tar -C "$R/var/lib/testgem" --exclude='testgem.db*' -czf "$D/files.tar.gz" .
find "$R/var/backups/testgem" -mindepth 1 -maxdepth 1 -mtime +14 -exec rm -rf {} +
EOF
chmod +x "$T/fake/"* "$T/root/usr/local/bin/testgem-backup"

export PATH=$T/fake:$PATH
case $(uname -m) in aarch64|arm64) arch=arm64 ;; *) arch=amd64 ;; esac
cleanup() {
  systemctl stop testgem >/dev/null 2>&1 || true
  rm -rf "$T"
}
trap cleanup EXIT

[[ $(bash -c 'command -v sudo') == "$T/fake/sudo" ]] || { echo "The fake sudo is not first in PATH. Stopped." >&2; exit 1; }
if curl -s -m 2 -o /dev/null http://127.0.0.1:8798/; then echo "Port 8798 is in use. Stopped." >&2; exit 1; fi

# ---- The old version on the fake server -------------------------------------

echo "Building the old version"
make web >/dev/null
go build -o "$T/root/usr/local/bin/testgem" ./cmd/testgem
cp "$T/root/usr/local/bin/testgem" "$T/old-testgem"
systemctl restart testgem
for _ in $(seq 1 40); do curl -s -o /dev/null http://127.0.0.1:8798/ && break; sleep 0.25; done

# ---- Helpers -----------------------------------------------------------------

failures=0
ok()  { printf '  \033[32mok\033[0m   %s\n' "$1"; }
bad() { printf '  \033[31mFAIL\033[0m %s\n' "$1"; failures=$((failures + 1)); case_failed=yes; }
check() { local what=$1; shift; if "$@"; then ok "$what"; else bad "$what"; fi; }
prog() { sha256sum "$T/root/usr/local/bin/testgem" | cut -d ' ' -f 1; }

# run "case" "typed input" [publish.sh options] -- [env NAME=value ...]
run() {
  local name=$1 input=$2; shift 2
  local opts=()
  while [[ $# -gt 0 && $1 != -- ]]; do opts+=("$1"); shift; done
  [[ ${1:-} == -- ]] && shift
  show_output
  : >"$T/sudo.log"; : >"$T/sudo-u.log"; : >"$T/ssh.log"
  before=$(prog)
  echo
  echo "Case: $name"
  set +e
  printf '%b' "$input" | env "$@" ./scripts/publish.sh "${opts[@]}" >"$T/out.txt" 2>&1
  code=$?
  set -e
}
# After a case with a failed check: its output, to find the cause.
case_failed=no
show_output() {
  if [[ $case_failed == yes ]]; then
    echo "  Output of this case:"; sed 's/\x1b\[[0-9;]*m//g' "$T/out.txt" | tail -n 30 | sed 's/^/    | /'
  fi
  case_failed=no
}
said() { grep -q -- "$1" "$T/out.txt"; }
no_sudo() { [[ ! -s $T/sudo.log ]]; }
unchanged() { [[ $(prog) == "$before" ]]; }
failed() { [[ $code -ne 0 ]]; }

# ---- Cases -------------------------------------------------------------------

run "a normal update" 'fake-server\ny\n'
built=$(sha256sum "bin/release/testgem-linux-$arch" | cut -d ' ' -f 1)
check "exit 0" test "$code" -eq 0
check "the server runs the new build" test "$(prog)" = "$built"
check "the old program is kept as testgem.previous" test "$(sha256sum "$T/root/usr/local/bin/testgem.previous" | cut -d ' ' -f 1)" = "$before"
check "the release note names the commit" grep -q "^$(git rev-parse --short HEAD) " "$T/root/usr/local/share/testgem/release"
check "a backup of the database was made" test -s "$T/root/var/backups/testgem/$(date +%F)/testgem.db"
check "the backup ran from / as the user testgem" grep -qx "cwd /" "$T/sudo-u.log"
check "the tests ran" said "fake make test"
check "the site check passed" said "Done. http://127.0.0.1:8798 runs"
upload_dir=$(grep -o '/tmp/testgem-publish\.[A-Za-z0-9]*' "$T/ssh.log" | head -n 1)
check "the upload folder on the server is removed" test ! -e "$upload_dir"

run "the person answers no" 'fake-server\nn\n' --skip-tests
check "stops" failed
check "no sudo on the server" no_sudo
check "the program is unchanged" unchanged

run "the tests fail" 'fake-server\ny\n' -- FAKE_MAKE_FAIL=test
check "stops" failed
check "says that the tests failed" said "The tests failed"
check "no sudo on the server" no_sudo

mv "$T/root/usr/local/bin/testgem-backup" "$T/backup.keep"
run "no backup script, the person answers no" 'fake-server\nn\n' --skip-tests
mv "$T/backup.keep" "$T/root/usr/local/bin/testgem-backup"
check "stops" failed
check "warns about the backup script" said "no backup script"
check "no sudo on the server" no_sudo

run "the upload is broken" 'fake-server\ny\n' --skip-tests -- FAKE_CORRUPT=1
check "stops" failed
check "says that the upload is broken" said "uploaded program is broken"
check "no sudo on the server" no_sudo
check "the program is unchanged" unchanged

run "the new version does not start" 'fake-server\ny\n' --skip-tests -- FAKE_FAIL=1 FAKE_ENV="TESTGEM_PUBLIC_URL=http://127.0.0.1:8798 TESTGEM_ADDR=:8797 TESTGEM_DATA_DIR=$T/root/var/lib/testgem TESTGEM_DATABASE_URL=sqlite:$T/root/var/lib/testgem/testgem.db" TESTGEM_TEST_WAIT=3
check "stops" failed
check "says that testgem did not answer" said "testgem did not answer"
check "gives the steps back to the old version" said "testgem.previous"
check "checks :8797 as 127.0.0.1:8797" grep -q "http://127.0.0.1:8797/api/session" "$T/ssh.log"
check "the release note says: not confirmed" grep -q "(not confirmed" "$T/root/usr/local/share/testgem/release"

# Two failed publishes in a row: the second keeps the program and the data copy
# of the last version that worked.
cp "$T/old-testgem" "$T/root/usr/local/bin/testgem"
echo "v-old, published by hand" >"$T/root/usr/local/share/testgem/release"
old=$(prog)
copies() { find "$T/root/var/backups/testgem" -maxdepth 1 -name 'publish-*' | wc -l; }
copies_before=$(copies)
run "a publish fails" 'fake-server\ny\n' --skip-tests -- FAKE_FAIL=1 TESTGEM_TEST_WAIT=2
first_copy=$(grep -o "$T/root/var/backups/testgem/publish-[0-9-]*" "$T/out.txt" | head -n 1)
check "makes a data copy for this publish" test -s "$first_copy/testgem.db"
check "testgem.previous is the version that worked" test "$(sha256sum "$T/root/usr/local/bin/testgem.previous" | cut -d ' ' -f 1)" = "$old"
sleep 1 # the data copies have the time in seconds in their names
run "the next publish fails too" 'fake-server\ny\n' --skip-tests -- FAKE_FAIL=1 TESTGEM_TEST_WAIT=2
check "warns that the last publish did not finish" said "The last publish did not finish"
check "shows the version on the server as not confirmed" grep -q "Now on server:.*(not confirmed" "$T/out.txt"
check "keeps testgem.previous" test "$(sha256sum "$T/root/usr/local/bin/testgem.previous" | cut -d ' ' -f 1)" = "$old"
check "keeps the first data copy" test -s "$first_copy/testgem.db"
check "the steps back use the first data copy" said "cp $first_copy/testgem.db"
check "one new data copy for each publish" test "$(copies)" -eq $((copies_before + 2))

# Settings in a settings file of the service win over its Environment= lines.
printf 'TESTGEM_ADDR=127.0.0.1:8798\n# a note\nTESTGEM_PUBLIC_URL="http://127.0.0.1:8798"\n' >"$T/root/etc-testgem.env"
run "the settings are in a settings file" 'fake-server\ny\n' --skip-tests -- FAKE_ENV="TESTGEM_ADDR=127.0.0.1:1 TESTGEM_DATA_DIR=$T/root/var/lib/testgem" FAKE_ENVFILES="/etc-testgem.env (ignore_errors=no)" TESTGEM_TEST_WAIT=5
check "exit 0" test "$code" -eq 0
check "checks the address of the settings file" grep -q "http://127.0.0.1:8798/api/session" "$T/ssh.log"
check "checks the site of the settings file" said "Done. http://127.0.0.1:8798 runs"

chmod 000 "$T/root/etc-testgem.env"
run "the settings file cannot be read" 'fake-server\ny\n' --skip-tests -- FAKE_ENVFILES="/etc-testgem.env (ignore_errors=no)"
check "stops" failed
check "names the settings file" said "reads its settings from /etc-testgem.env"
check "no sudo on the server" no_sudo
chmod 644 "$T/root/etc-testgem.env"

# A relative data folder with a space, and a working folder.
run "a relative data folder with a space" 'fake-server\ny\n' --skip-tests -- FAKE_FAIL=1 FAKE_ENV="TESTGEM_PUBLIC_URL=http://127.0.0.1:8798 TESTGEM_ADDR=127.0.0.1:8797 \"TESTGEM_DATA_DIR=test gem\"" FAKE_WORKDIR=/srv/tg TESTGEM_TEST_WAIT=2
check "stops" failed
check "the steps back name the full path, quoted" said 'cp .*/testgem.db /srv/tg/test\\ gem/testgem.db'

# The addresses in a local settings file (.env): no questions for them.
# The service has no TESTGEM_PUBLIC_URL, so the site comes from the file.
# Each value has a note after it: the note is not part of the value.
printf '# my server\nexport PUBLISH_SSH=fake-server  # main server\nPUBLISH_SITE="http://127.0.0.1:8798" # public\r\n' >"$T/local.env"
run "the addresses are in .env" 'y\n' --skip-tests -- PUBLISH_ENV_FILE="$T/local.env" FAKE_ENV="TESTGEM_ADDR=127.0.0.1:8798 TESTGEM_DATA_DIR=$T/root/var/lib/testgem TESTGEM_DATABASE_URL=sqlite:$T/root/var/lib/testgem/testgem.db"
check "exit 0" test "$code" -eq 0
check "does not ask for the SSH address" bash -c '! grep -q "SSH address of the server" "$1"' _ "$T/out.txt"
check "does not ask for the site" bash -c '! grep -q "Address of the site" "$1"' _ "$T/out.txt"
check "connects to the address of the file" said "Connecting to fake-server$"
check "checks the site of the file" said "Done. http://127.0.0.1:8798 runs"

run "an environment variable wins over .env" 'n\n' --skip-tests -- PUBLISH_ENV_FILE="$T/local.env" PUBLISH_SSH=other-server
check "connects to the address of the variable" said "Connecting to other-server"
check "no sudo on the server" no_sudo

printf "PUBLISH_SSH='fake-server' # in single quotes\n" >"$T/quoted.env"
run "an address in single quotes with a note" 'n\n' --skip-tests -- PUBLISH_ENV_FILE="$T/quoted.env"
check "connects to the address in the quotes" said "Connecting to fake-server\$"

run "the address is in .env, and no terminal is open" 'y\n' --skip-tests -- PUBLISH_ENV_FILE="$T/local.env" PUBLISH_TEST_TTY="$T/no-such-folder/tty"
check "stops" failed
check "says why" said "no terminal is open here"
check "does not connect to the server" test ! -s "$T/ssh.log"

echo
show_output
# A relative path from the parent folder: the script changes its folder before it reads itself.
(repo=$PWD && cd .. && "$(basename "$repo")/scripts/publish.sh" --help) >"$T/out.txt" 2>&1 || true
check "--help works from another folder" said "Publishes the code of this folder"

echo
if (( failures > 0 )); then
  printf '\033[31m%d check(s) failed.\033[0m\n' "$failures"
  exit 1
fi
printf '\033[32mAll checks passed.\033[0m\n'
