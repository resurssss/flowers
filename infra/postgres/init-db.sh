#!/bin/sh
# Creates a database and a user for each service. Runs once, on an empty volume,
# by the postgres image from /docker-entrypoint-initdb.d. Passwords come from the
# environment (.env): a plain .sql file cannot read environment variables.
# The alpine image has no bash, so this is plain sh.
set -eu

create_db() {
  name="$1"
  password="$2"
  psql -v ON_ERROR_STOP=1 -v pass="$password" --username "$POSTGRES_USER" --dbname postgres <<SQL
CREATE USER "${name}" WITH PASSWORD :'pass';
CREATE DATABASE "${name}_db" OWNER "${name}";
-- a service sees only its own database
REVOKE ALL ON DATABASE "${name}_db" FROM PUBLIC;
SQL
}

create_db catalog  "${CATALOG_DB_PASSWORD:?CATALOG_DB_PASSWORD is not set}"
create_db order    "${ORDER_DB_PASSWORD:?ORDER_DB_PASSWORD is not set}"
create_db payment  "${PAYMENT_DB_PASSWORD:?PAYMENT_DB_PASSWORD is not set}"
create_db delivery "${DELIVERY_DB_PASSWORD:?DELIVERY_DB_PASSWORD is not set}"
