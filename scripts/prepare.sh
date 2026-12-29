#!/bin/bash
set -euo pipefail

cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
go mod download

# Локально PostgreSQL запускаем вручную, в CI его поднимает GitHub Actions.
export PGHOST="${POSTGRES_HOST:-localhost}"
export PGPORT="${POSTGRES_PORT:-5432}"
export PGDATABASE="${POSTGRES_DB:-project-sem-1}"
export PGUSER="${POSTGRES_USER:-validator}"
export PGPASSWORD="${POSTGRES_PASSWORD:-val1dat0r}"

psql -X --no-password --set=ON_ERROR_STOP=1 <<'SQL'
CREATE TABLE IF NOT EXISTS prices (
    id bigint NOT NULL,
    name text NOT NULL,
    category text NOT NULL,
    price numeric NOT NULL,
    create_date date NOT NULL
);
SQL