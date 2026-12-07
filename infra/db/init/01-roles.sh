#!/usr/bin/env bash
# Membuat peran runtime (saas_api, saas_worker) + password dev SEBELUM migrasi.
# Migrasi goose 00003 juga membuat peran secara idempoten (tanpa password) dan
# memberikan grants — script ini hanya memastikan password dev terpasang.
# Di production: peran & password dibuat DBA dari secret manager, bukan script ini.
set -euo pipefail

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" <<-SQL
    DO \$\$
    BEGIN
        IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'saas_api') THEN
            CREATE ROLE saas_api LOGIN;
        END IF;
        IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'saas_worker') THEN
            CREATE ROLE saas_worker LOGIN;
        END IF;
    END
    \$\$;
    ALTER ROLE saas_api PASSWORD '${SAAS_API_PASSWORD:-dev-api-pass}';
    ALTER ROLE saas_worker PASSWORD '${SAAS_WORKER_PASSWORD:-dev-worker-pass}';
SQL
