#!/bin/sh
# One backup run (inside the backup container): MySQL dump + uploads archive,
# verified, then backups older than BACKUP_KEEP_DAYS are removed.
set -eu
STAMP="$(date -u +%Y%m%d_%H%M%S)"
DB_FILE="/backups/db_${MYSQL_DATABASE}_${STAMP}.sql.gz"
mysqldump -h mysql -uroot --single-transaction --routines --triggers --no-tablespaces "$MYSQL_DATABASE" | gzip > "$DB_FILE.tmp"
gzip -t "$DB_FILE.tmp"
# A truncated dump must never look like a good backup.
[ "$(gzip -dc "$DB_FILE.tmp" | grep -c '^CREATE TABLE')" -gt 0 ] || { rm -f "$DB_FILE.tmp"; echo "backup has no tables" >&2; exit 1; }
mv "$DB_FILE.tmp" "$DB_FILE"
tar -C /uploads -czf "/backups/uploads_${STAMP}.tar.gz" .
find /backups -name '*.gz' -mtime +"${BACKUP_KEEP_DAYS:-14}" -delete
echo "backup OK: $DB_FILE"
