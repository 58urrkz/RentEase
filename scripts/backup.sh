#!/bin/bash
set -euo pipefail
umask 077
export LC_ALL=C
probe='SELECT id FROM household LIMIT 1'
prefix=rent
sessions=(sessions)
if [[ ${RENT_PLATFORM:-0} == 1 ]]; then
  probe='SELECT account_id FROM account_recovery LIMIT 1'
  prefix=platform
  sessions=(platform_sessions resident_sessions operator_sessions account_recovery)
fi

fail() { echo "Backup: $1" >&2; exit 1; }
cd /backup

# Inspect the newest generation, even when only one member of the pair
# survives. Copying an old file or touching its mtime cannot renew it.
check_latest() {
  local path name latest="" stamp now hash
  shopt -s nullglob
  for path in "$prefix"-*.sql "$prefix"-*.sql.sha256; do
    name=${path%.sha256}
    [[ $name =~ ^$prefix-[0-9]{8}-[0-9]{6}-[0-9]{9}\.sql$ ]] || continue
    if [[ $name > $latest ]]; then latest=$name; fi
  done
  [[ -n $latest ]] || fail "no completed generation"
  for path in "$latest" "$latest.sha256"; do
    [[ -f $path && ! -L $path && -s $path ]] || fail "missing or empty backup pair"
  done
  stamp=${latest#*-}
  stamp=$(date -u -d "${stamp:0:8} ${stamp:9:2}:${stamp:11:2}:${stamp:13:2}" +%s) || fail "invalid UTC timestamp"
  now=$(date -u +%s)
  (( stamp <= now + 60 && now - stamp < 26*3600 )) || fail "expired or future timestamp"
  [[ $(stat -c %s "$latest.sha256") == $((67+${#latest})) ]] || fail "invalid checksum record"
  hash=$(sha256sum -- "$latest")
  [[ $(<"$latest.sha256") == "$hash" ]] || fail "checksum mismatch"
  echo "verified $latest"
}

case ${1:-} in
  check) check_latest; exit 0 ;;
  once|"") ;;
  *) fail "unknown operation" ;;
esac

for attempt in {1..36}; do
  if mysql -hdb -urent rent -e "$probe" >/dev/null; then break; fi
  if (( attempt == 36 )); then echo "Backup source not ready" >&2; exit 1; fi
  sleep 5
done
skip=()
for table in "${sessions[@]}"; do skip+=("--ignore-table=rent.$table"); done
dump=(mysqldump -hdb -urent --single-transaction --no-tablespaces --set-gtid-purged=OFF --hex-blob)
cleanup() {
  if [[ -n ${tmp:-} ]]; then rm -f -- "$tmp" "$tmp.sha256"; fi
}
trap cleanup EXIT
while true; do
  file="$prefix-$(date -u +%Y%m%d-%H%M%S-%N).sql"
  tmp=$(mktemp ".$prefix.XXXXXXXX.partial")
  "${dump[@]}" "${skip[@]}" rent > "$tmp"
  "${dump[@]}" --no-data rent "${sessions[@]}" >> "$tmp"
  [[ -s $tmp ]] || fail "empty dump"
  hash=$(sha256sum -- "$tmp")
  printf '%s  %s\n' "${hash%% *}" "$file" > "$tmp.sha256"
  # Publish the SQL last. A collision must never overwrite an existing dump.
  [[ ! -e $file && ! -e $file.sha256 ]] || fail "generation already exists"
  mv -n -- "$tmp.sha256" "$file.sha256"
  [[ ! -e $tmp.sha256 ]] || fail "checksum not published"
  mv -n -- "$tmp" "$file"
  [[ ! -e $tmp ]] || fail "dump not published"
  tmp=""
  echo "created /backup/$file"
  if [ "${1:-}" = once ]; then exit 0; fi
  sleep 86400
done
