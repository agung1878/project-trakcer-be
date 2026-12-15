#!/bin/sh
set -eu

: "${MIGRATION_DB_PASSWORD:?}"
: "${APP_DB_PASSWORD:?}"

# The official PostgreSQL entrypoint runs this only on a fresh data volume.
psql -X -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" \
  --set=migration_password="$MIGRATION_DB_PASSWORD" \
  --set=app_password="$APP_DB_PASSWORD" <<'SQL'
CREATE ROLE tracker_migrator LOGIN PASSWORD :'migration_password'
    NOSUPERUSER NOCREATEDB NOCREATEROLE;
CREATE ROLE tracker_app LOGIN PASSWORD :'app_password'
    NOSUPERUSER NOCREATEDB NOCREATEROLE;
ALTER DATABASE project_tracker OWNER TO tracker_migrator;
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT USAGE, CREATE ON SCHEMA public TO tracker_migrator;
GRANT USAGE ON SCHEMA public TO tracker_app;
SQL
