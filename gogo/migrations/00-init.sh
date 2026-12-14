#!/usr/bin/env bash
set -euo pipefail

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" \
    -v task_password="$TASK_DB_PASSWORD" \
    -v dependency_password="$DEPENDENCY_DB_PASSWORD" \
    -v reminder_password="$REMINDER_DB_PASSWORD" <<'SQL'
CREATE ROLE task_app LOGIN PASSWORD :'task_password';
CREATE ROLE dependency_app LOGIN PASSWORD :'dependency_password';
CREATE ROLE reminder_app LOGIN PASSWORD :'reminder_password';

CREATE DATABASE tasks_db OWNER task_app;
CREATE DATABASE dependencies_db OWNER dependency_app;
CREATE DATABASE reminders_db OWNER reminder_app;

REVOKE CONNECT ON DATABASE tasks_db, dependencies_db, reminders_db FROM PUBLIC;

\connect tasks_db
SET ROLE task_app;
\i /migrations/tasks.sql

\connect dependencies_db
SET ROLE dependency_app;
\i /migrations/dependencies.sql

\connect reminders_db
SET ROLE reminder_app;
\i /migrations/reminders.sql
SQL
