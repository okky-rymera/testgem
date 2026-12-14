#!/usr/bin/env bash
# Publishes the code of this folder to a testgem server.
#
#   ./scripts/publish.sh               test, build, back up, install, restart, check
#   ./scripts/publish.sh --skip-tests  the same without `make test` and `make lint`
#
# Run it on your own computer, from any folder. It asks one question before it
# changes anything on the server.
#
# To skip the questions for the addresses, put them in the file .env at the top
# of this folder (git ignores it):
#
#   PUBLISH_SSH=user@host      the SSH address (user@host, ssh://user@host:port,
#                              or a Host of ~/.ssh/config)
#   PUBLISH_SITE=https://...   the site to check after the update, used only when
#                              the service has no TESTGEM_PUBLIC_URL
#
# A value in quotes ends at the closing quote. A value with no quotes ends
# before " #", so a note can follow it. An environment variable with the same
# name wins over .env. With no value, the script asks. When PUBLISH_SSH has a
# value, the script runs only in a terminal: with nobody to answer, it stops
# before it connects. (PUBLISH_ENV_FILE and PUBLISH_TEST_TTY are for the tests.)
#
# The server must have:
#   - the program at /usr/local/bin/testgem
#   - the systemd service "testgem", which runs as the user "testgem"
#   - the backup script /usr/local/bin/testgem-backup. The script runs it as the
#     user "testgem". It must copy the database with sqlite3 ".backup" to
#     /var/backups/testgem/<date>/testgem.db (date as `date +%F`). If it is
#     missing, the script asks if it can go on with no backup.
#
# Before each install the script also copies the database to
# /var/backups/testgem/publish-<date>-<time>, and it writes the published commit
# to /usr/local/share/testgem/release. When a publish does not finish, that note
# says "not confirmed", and the next publish keeps testgem.previous and the data
# copy of the last version that worked.
#
# Tests: ./scripts/publish.test.sh (a fake server on this machine, no sudo).
#
# On the server the script uses sudo: the server asks for your password one time.
# `make test` needs Docker (it starts the test PostgreSQL).

set -euo pipefail

self=$(realpath "${BASH_SOURCE[0]}")
cd "$(dirname "$self")/.."

say()  { printf '\033[1m==>\033[0m %s\n' "$*"; }
warn() { printf '\033[33mWarning:\033[0m %s\n' "$*"; }
fail() { printf '\033[31mStopped:\033[0m %s\n' "$*" >&2; exit 1; }

# confirm "question": true when the person types y or yes. The default is no.
confirm() {
  local answer
  read -r -p "$1 [y/N] " answer || true
  [[ $answer =~ ^[Yy]([Ee][Ss])?$ ]]
}

usage() { awk 'NR > 1 && !/^#/ { exit } NR > 1 { sub(/^# ?/, ""); print }' "$self"; }

skip_tests=no
for arg in "$@"; do
  case $arg in
    --skip-tests) skip_tests=yes ;;
    -h|--help) usage; exit 0 ;;
    *) usage >&2; fail "Unknown option: $arg" ;;
  esac
done

for tool in git go pnpm make ssh curl sha256sum; do
  command -v "$tool" >/dev/null 2>&1 || fail "\"$tool\" is not installed."
done

# ---- What will be published -------------------------------------------------

problems=()
dirty=no
if [[ -n $(git status --porcelain) ]]; then
  dirty=yes
  problems+=("You have changes that are not committed. The server would get code that is not in git.")
fi
branch=$(git rev-parse --abbrev-ref HEAD)
[[ $branch == trunk ]] || problems+=("You are on the branch \"$branch\", not on trunk.")
if git fetch -q origin 2>/dev/null; then
  if counts=$(git rev-list --left-right --count '@{u}...HEAD' 2>/dev/null); then
    read -r behind ahead <<<"$counts"
    (( ahead > 0 )) && problems+=("$ahead commit(s) are not pushed to GitHub.")
    (( behind > 0 )) && problems+=("GitHub has $behind newer commit(s) that you did not pull.")
  else
    problems+=("The branch \"$branch\" is not on GitHub.")
  fi
else
  problems+=("Could not reach GitHub, so the script cannot compare your code with it.")
fi

release="$(git rev-parse --short HEAD) $(git log -1 --format=%s)"
[[ $dirty == yes ]] && release+=" (with changes that are not committed)"

# ---- The server --------------------------------------------------------------

# local_setting NAME: the value of NAME in the environment, else in .env (empty
# when neither has it). The file is read, never run. A value in quotes ends at
# the closing quote. A value with no quotes ends before " #" (a note).
env_file=${PUBLISH_ENV_FILE:-.env}
local_setting() {
  if [[ -n ${!1:-} ]]; then printf '%s' "${!1}"; return; fi
  [[ -r $env_file ]] || return 0
  local value
  value=$(sed -nE "s/^[[:space:]]*(export[[:space:]]+)?$1[[:space:]]*=[[:space:]]*//p" "$env_file" | tail -n 1)
  value=${value%$'\r'}
  if [[ $value =~ ^\"([^\"]*)\" || $value =~ ^\'([^\']*)\' ]]; then
    value=${BASH_REMATCH[1]}
  else
    value=$(sed -E 's/(^|[[:space:]]+)#.*$//; s/[[:space:]]+$//' <<<"$value")
  fi
  printf '%s' "$value"
}

echo
dest=$(local_setting PUBLISH_SSH)
if [[ -z $dest ]]; then
  read -r -p "SSH address of the server (user@host, ssh://user@host:port, or a Host of ~/.ssh/config): " dest
elif ! { : <"${PUBLISH_TEST_TTY:-/dev/tty}"; } 2>/dev/null; then
  # The address was not typed, and no person can answer the questions (a job, or
  # a Claude session). Stop before the script connects to the server.
  fail "The address $dest comes from PUBLISH_SSH, and no terminal is open here. Run the script from a terminal."
fi
dest=${dest//[[:space:]]/}
[[ -n $dest ]] || fail "No address."

work=$(mktemp -d /tmp/tgp.XXXXXX)
# One SSH connection for all the steps, so that a password is asked one time.
ssh_opts=(-o ControlMaster=auto -o "ControlPath=$work/ssh-%C" -o ControlPersist=300)
dir=
cleanup() {
  # install.sh removes the upload folder itself; this covers a stop before it runs.
  [[ -n $dir ]] && { ssh "${ssh_opts[@]}" "$dest" "rm -rf $dir" >/dev/null 2>&1 || true; }
  ssh "${ssh_opts[@]}" -O exit "$dest" >/dev/null 2>&1 || true
  rm -rf "$work"
}
trap cleanup EXIT
remote() { ssh "${ssh_opts[@]}" "$dest" "$@"; }

say "Connecting to $dest"
# TESTGEM_TEST_ROOT is empty on a real server. Only the tests of this script set it.
info=$(remote bash -s <<'EOF'
R=${TESTGEM_TEST_ROOT:-}
printf 'arch=%s\n' "$(uname -m)"
if systemctl cat testgem >/dev/null 2>&1; then echo service=yes; else echo service=no; fi
printf 'active=%s\n' "$(systemctl is-active testgem 2>/dev/null || true)"
printf 'env=%s\n' "$(systemctl show -p Environment --value testgem 2>/dev/null || true)"
printf 'workdir=%s\n' "$(systemctl show -p WorkingDirectory --value testgem 2>/dev/null || true)"
# Settings files (EnvironmentFile=): one "path (ignore_errors=...)" a line.
systemctl show -p EnvironmentFiles --value testgem 2>/dev/null | while read -r file _; do
  [ -n "$file" ] || continue
  if [ -r "$R$file" ]; then
    grep -E '^[[:space:]]*[A-Za-z_][A-Za-z0-9_]*=' "$R$file" | sed 's/^[[:space:]]*/envfile=/'
  elif [ -e "$R$file" ]; then
    printf 'unreadable=%s\n' "$file"
  fi
done
if [ -x "$R/usr/local/bin/testgem-backup" ]; then echo backup=yes; else echo backup=no; fi
printf 'release=%s\n' "$(head -n 1 "$R/usr/local/share/testgem/release" 2>/dev/null || echo 'unknown (installed by hand)')"
if command -v curl >/dev/null 2>&1; then echo curl=yes; else echo curl=no; fi
EOF
) || fail "Could not connect to $dest with SSH."

field() { sed -n "s/^$1=//p" <<<"$info" | head -n 1; }

unreadable=$(sed -n 's/^unreadable=//p' <<<"$info" | head -n 1)
[[ -z $unreadable ]] || fail "The service reads its settings from $unreadable, and $dest cannot read that file. Make it readable for this SSH user, or put the TESTGEM_ settings in Environment= lines of the service."

# All settings of the service, one NAME=value a line. systemd puts a value with
# spaces in double quotes; xargs takes the quotes away. A settings file wins
# over an Environment= line, as in systemd, so its lines come last.
settings=$(
  xargs -r -n 1 printf '%s\n' <<<"$(field env)" 2>/dev/null || true
  sed -n 's/^envfile=//p' <<<"$info" | sed -E 's/^([^=]*)="(.*)"$/\1=\2/; s/^([^=]*)='"'"'(.*)'"'"'$/\1=\2/'
)
setting() { sed -n "s/^$1=//p" <<<"$settings" | tail -n 1; }

# A relative path is relative to the working folder of the service ("/" when it has none).
workdir=$(field workdir)
absolute() { if [[ $1 == /* ]]; then echo "$1"; else echo "${workdir:-}/$1" | sed 's#^/*#/#'; fi; }

[[ $(field service) == yes ]] || fail "The server has no service called \"testgem\". Install testgem on the server first (see the top of scripts/publish.sh)."

case $(field arch) in
  x86_64|amd64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) fail "The server has the chip type \"$(field arch)\". The script builds for x86_64 and aarch64 only." ;;
esac

# The address that testgem listens on, as the server itself can reach it.
addr=$(setting TESTGEM_ADDR)
addr=${addr:-127.0.0.1:8787}
port=${addr##*:}
host=${addr%:*}
case $host in ""|0.0.0.0|"[::]"|"::") host=127.0.0.1 ;; esac
health="http://$host:$port/api/session"

# The database file, for the steps to go back to the old version.
db_url=$(setting TESTGEM_DATABASE_URL)
data_dir=$(setting TESTGEM_DATA_DIR)
case $db_url in
  sqlite:*) db_file=$(absolute "${db_url#sqlite:}") ;;
  postgres*) db_file=postgres ;;
  *) db_file=$(absolute "${data_dir:-data}/testgem.db") ;;
esac

site=$(setting TESTGEM_PUBLIC_URL)
[[ -n $site ]] || site=$(local_setting PUBLISH_SITE)
if [[ -z $site ]]; then
  read -r -p "Address of the site, to check it after the update (empty: no check): " site
fi
site=${site%/}

backup=$(field backup)
if [[ $backup == no ]]; then
  warn "The server has no backup script (/usr/local/bin/testgem-backup)."
  confirm "Publish with no backup? You cannot go back to the old data." || fail "Nothing changed. Add the backup script first (see the top of scripts/publish.sh)."
fi
[[ $(field release) == *"(not confirmed"* ]] \
  && problems+=("The last publish did not finish. This publish keeps testgem.previous and the data copy of the last version that worked.")
[[ $db_file == postgres ]] && warn "testgem uses PostgreSQL on this server. The backup script copies only a SQLite file. Back up PostgreSQL yourself first."

# ---- Ask before the work -----------------------------------------------------

echo
echo "  Server:          $dest ($(field arch), testgem is $(field active))"
echo "  Site:            ${site:-not checked}"
echo "  Now on server:   $(field release)"
echo "  To publish:      $release"
echo "  Tests:           $([[ $skip_tests == yes ]] && echo 'skipped' || echo 'make test and make lint')"
echo "  Backup first:    $backup"
for p in "${problems[@]}"; do warn "$p"; done
echo
confirm "Publish?" || fail "Nothing changed."

# ---- Test and build -----------------------------------------------------------

if [[ $skip_tests == no ]]; then
  say "Running the tests (make test)"
  make test || fail "The tests failed. Nothing changed on the server."
  say "Running the lint (make lint)"
  make lint || fail "The lint failed. Nothing changed on the server."
fi

say "Building the screens"
make web >/dev/null || fail "The screens did not build. Nothing changed on the server."
say "Building the program for linux/$arch"
mkdir -p bin/release
out=bin/release/testgem-linux-$arch
CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -trimpath -ldflags "-s -w" -o "$out" ./cmd/testgem \
  || fail "The program did not build. Nothing changed on the server."
sha=$(sha256sum "$out" | cut -d ' ' -f 1)

# ---- Upload and install ------------------------------------------------------

say "Uploading ($(du -h "$out" | cut -f 1))"
dir=$(remote mktemp -d /tmp/testgem-publish.XXXXXX) || fail "Could not make a folder on the server."
remote "cat > $dir/testgem" <"$out" || fail "The upload failed. Nothing changed on the server."
printf '%s, published %s\n' "$release" "$(date '+%Y-%m-%d %H:%M %Z')" | remote "cat > $dir/release.txt"
remote "cat > $dir/install.sh" <<'EOF'
#!/usr/bin/env bash
# Runs on the server: publish.sh uploads it next to the new program.
set -euo pipefail
dir=$1 sha=$2 health=$3 backup=$4 db_file=$5
R=${TESTGEM_TEST_ROOT:-}   # empty on a real server; only publish.test.sh sets it (and TESTGEM_TEST_WAIT)
bin=$R/usr/local/bin/testgem
release_dir=$R/usr/local/share/testgem
release_file=$release_dir/release
# The data copy that belongs to testgem.previous (empty: no copy).
rollback_file=$release_dir/rollback
backups=$R/var/backups/testgem
not_confirmed="(not confirmed: testgem did not answer after this publish)"

say()  { printf '\033[1m==>\033[0m %s\n' "$*"; }
fail() { printf '\033[31mStopped:\033[0m %s\n' "$*" >&2; exit 1; }
trap 'rm -rf "$dir"' EXIT
# Work from /: "sudo -u testgem" keeps the current folder, and the user testgem
# cannot open the home folder of the SSH user. Then find in the backup fails.
cd /

echo "$sha  $dir/testgem" | sha256sum --check --status \
  || fail "The uploaded program is broken. Nothing changed on the server. Run the script again."

# The program now on the server worked, unless the last publish did not finish.
last_worked=yes
grep -qF "(not confirmed" "$release_file" 2>/dev/null && last_worked=no

say "The server can ask for your sudo password now."
sudo -v

copy=
if [[ $backup == yes ]]; then
  say "Backing up the data"
  sudo -u testgem "$R/usr/local/bin/testgem-backup" || fail "The backup failed. Nothing changed on the server."
  if [[ $db_file != postgres ]]; then
    # A copy for this publish only: the backup of the day is replaced by the next backup of the same day.
    copy=$backups/publish-$(date +%F-%H%M%S)
    { sudo -u testgem mkdir "$copy" && sudo -u testgem cp "$backups/$(date +%F)/testgem.db" "$copy/testgem.db"; } \
      || fail "The copy of the data for this publish failed. Nothing changed on the server."
    say "Data copy: $copy"
  fi
fi

sudo install -d -m 755 "$release_dir"
say "Installing the new program"
if [[ $last_worked == yes ]]; then
  [[ -e $bin ]] && sudo cp -p "$bin" "$bin.previous"
  printf '%s\n' "$copy" | sudo tee "$rollback_file" >/dev/null
else
  say "The last publish did not finish. testgem.previous and its data copy stay: they are the last version that worked."
fi
sudo install -m 755 "$dir/testgem" "$bin"
# Until testgem answers, the note says that this version is not confirmed.
printf '%s %s\n' "$(head -n 1 "$dir/release.txt")" "$not_confirmed" | sudo tee "$release_file" >/dev/null

say "Restarting testgem"
sudo systemctl restart testgem

say "Waiting for testgem to answer"
ok=no
for _ in $(seq 1 "${TESTGEM_TEST_WAIT:-90}"); do
  if command -v curl >/dev/null 2>&1; then
    curl -fsS -m 3 -o /dev/null "$health" 2>/dev/null && { ok=yes; break; }
  elif [[ $(systemctl is-active testgem) == active ]]; then
    sleep 5
    [[ $(systemctl is-active testgem) == active ]] && { ok=yes; break; }
  fi
  sleep 1
done

if [[ $ok == yes ]]; then
  sudo install -m 644 "$dir/release.txt" "$release_file"
  say "testgem runs the new version."
  exit 0
fi

echo
sudo journalctl -u testgem -n 30 --no-pager || true
echo
printf '\033[31mtestgem did not answer after the update. The new program stays installed.\033[0m\n'
echo "To go back to the last version that worked, run these commands on the server:"
echo
rollback=$(head -n 1 "$rollback_file" 2>/dev/null || true)
echo "  sudo systemctl stop testgem"
printf '  sudo install -m 755 %q %q\n' "$bin.previous" "$bin"
if [[ -n $rollback && $db_file != postgres ]]; then
  printf '  sudo -u testgem cp %q %q\n' "$rollback/testgem.db" "$db_file"
  printf '  sudo rm -f %q %q\n' "$db_file-wal" "$db_file-shm"
fi
echo "  sudo systemctl start testgem"
echo
[[ -n $rollback && $db_file != postgres ]] \
  && echo "The data copy is from just before the publish of that version: the changes after it are lost."
exit 1
EOF

say "Installing on the server"
# SSH joins the words with spaces, and the shell of the server splits them again.
ssh "${ssh_opts[@]}" -t "$dest" "$(printf '%q ' bash "$dir/install.sh" "$dir" "$sha" "$health" "$backup" "$db_file")" \
  || fail "The update did not finish. Read the messages above."

# ---- Check from outside ------------------------------------------------------

if [[ -n $site ]]; then
  say "Checking $site"
  if grep -q '"setup_needed"' <<<"$(curl -fsS -m 15 "$site/api/session" 2>/dev/null || true)"; then
    say "Done. $site runs $release"
  else
    warn "testgem runs on the server, but $site/api/session does not answer as expected. Check Cloudflare and the firewall."
    exit 1
  fi
else
  say "Done. The server runs $release"
fi
