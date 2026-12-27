#!/bin/bash
# Run only in an empty, temporary /backup filesystem. No database needed.
set -euo pipefail
cd /backup
[[ -z $(ls -A) ]] || exit 1
reject() {
  local message
  if message=$(bash /backup.sh check 2>&1); then
    echo "Expected failed probe: $1" >&2
    exit 1
  fi
  [[ $message == "Backup: $1" ]] || { echo "Unexpected probe result: $message" >&2; exit 1; }
}
pair() {
  printf 'SELECT 1;\n' > "$1"
  sha256sum "$1" > "$1.sha256"
}
stamp() { date -u -d "$1" +%Y%m%d-%H%M%S-%N; }

reject 'no completed generation'
pair "platform-$(stamp now).sql"
touch rent-20250101-000000.sql .rent.test.partial
reject 'no completed generation'
old="rent-$(stamp '27 hours ago').sql"
pair "$old"
touch "$old"
reject 'expired or future timestamp'
fresh="rent-$(stamp '1 hour ago').sql"
pair "$fresh"
bash /backup.sh check
new="rent-$(stamp now).sql"
touch "$new.partial"
bash /backup.sh check
printf 'incomplete' > "$new"
reject 'missing or empty backup pair'
pair "$new"
mv "$new" "$new.partial"
reject 'missing or empty backup pair'
mv "$new.partial" "$new"
printf 'changed' >> "$new"
reject 'checksum mismatch'
pair "$new"
bash /backup.sh check
pair "rent-$(stamp '2 hours').sql"
reject 'expired or future timestamp'
echo 'Freshness, clock skew, incomplete pairs, edition separation and newest-only integrity passed.'
