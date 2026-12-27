#!/bin/bash
set -euo pipefail
export MYSQL_PWD="$MYSQL_PASSWORD"
export LC_ALL=C
# Sort individual INSERTs so duplicate rows and identical attachments still count.
mysqldump -urent --single-transaction --no-tablespaces --set-gtid-purged=OFF \
  --hex-blob --compact --skip-extended-insert --no-create-info --skip-triggers \
  --ignore-table=rent.platform_sessions --ignore-table=rent.operator_sessions \
  --ignore-table=rent.resident_sessions --ignore-table=rent.account_recovery rent | sort | sha256sum
