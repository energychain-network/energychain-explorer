-- Postgres bootstrap. Loaded once on first container start.
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS btree_gin;
-- timescaledb is auto-loaded by the timescale image but explicit is fine.
CREATE EXTENSION IF NOT EXISTS timescaledb;

-- Read-only role used by the API service.
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'explorer_ro') THEN
    CREATE ROLE explorer_ro LOGIN PASSWORD 'explorer';
  END IF;
END
$$;
GRANT CONNECT ON DATABASE energychain_explorer TO explorer_ro;
GRANT USAGE ON SCHEMA public TO explorer_ro;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT ON TABLES TO explorer_ro;
