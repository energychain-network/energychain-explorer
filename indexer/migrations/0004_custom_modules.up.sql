-- =============================================================================
-- 0004_custom_modules: tables mirroring x/energy, x/oracle, x/identity, x/audit
-- =============================================================================

-- ----------- x/energy --------------------------------------------------------
CREATE TABLE IF NOT EXISTS energy_records (
  id              BIGINT      PRIMARY KEY,
  category        TEXT        NOT NULL,
  data_hash       BYTEA       NOT NULL,
  metadata        JSONB,
  submitter       TEXT        NOT NULL,
  batch_id        BIGINT,                         -- nullable: only set if part of a batch
  height          BIGINT      NOT NULL,
  tx_hash         BYTEA,
  block_time      TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS er_category_idx  ON energy_records (category, id DESC);
CREATE INDEX IF NOT EXISTS er_submitter_idx ON energy_records (submitter, id DESC);
CREATE INDEX IF NOT EXISTS er_height_idx    ON energy_records (height DESC);
CREATE INDEX IF NOT EXISTS er_meta_gin      ON energy_records USING GIN (metadata jsonb_path_ops);
CREATE INDEX IF NOT EXISTS er_hash_idx      ON energy_records (data_hash);

CREATE TABLE IF NOT EXISTS energy_batches (
  id              BIGINT      PRIMARY KEY,
  merkle_root     BYTEA       NOT NULL,
  size            INTEGER     NOT NULL,
  submitter       TEXT        NOT NULL,
  height          BIGINT      NOT NULL,
  tx_hash         BYTEA,
  block_time      TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS eb_submitter_idx ON energy_batches (submitter, id DESC);
CREATE INDEX IF NOT EXISTS eb_height_idx    ON energy_batches (height DESC);

-- daily aggregate (refresh from indexer, used by charts to avoid heavy queries)
CREATE MATERIALIZED VIEW IF NOT EXISTS mv_energy_daily AS
SELECT date_trunc('day', block_time) AS day,
       category,
       count(*)                       AS records,
       count(DISTINCT submitter)      AS submitters
FROM energy_records
GROUP BY 1, 2;
CREATE UNIQUE INDEX IF NOT EXISTS mv_energy_daily_idx ON mv_energy_daily (day, category);

-- ----------- x/oracle --------------------------------------------------------
CREATE TABLE IF NOT EXISTS oracle_data (
  feed_id         TEXT        NOT NULL,
  height          BIGINT      NOT NULL,
  value           NUMERIC(78,18),
  raw_value       JSONB,
  metadata        JSONB,
  oracle_addr     TEXT,
  block_time      TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (feed_id, height)
) PARTITION BY RANGE (height);
CREATE INDEX IF NOT EXISTS od_feed_time_idx ON oracle_data (feed_id, block_time DESC);
CREATE TABLE IF NOT EXISTS oracle_data_default PARTITION OF oracle_data DEFAULT;

CREATE TABLE IF NOT EXISTS oracle_feeds_latest (
  feed_id         TEXT        PRIMARY KEY,
  height          BIGINT      NOT NULL,
  value           NUMERIC(78,18),
  raw_value       JSONB,
  oracle_addr     TEXT,
  updated_at      TIMESTAMPTZ NOT NULL
);

-- ----------- x/identity ------------------------------------------------------
CREATE TABLE IF NOT EXISTS identity_records (
  address         TEXT        PRIMARY KEY,         -- bech32
  evm_address     BYTEA,
  role            TEXT        NOT NULL,
  status          TEXT        NOT NULL,            -- active / revoked / pending
  metadata        JSONB,
  registered_height BIGINT    NOT NULL,
  updated_height    BIGINT    NOT NULL,
  registered_at   TIMESTAMPTZ NOT NULL,
  updated_at      TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS ir_role_idx   ON identity_records (role, status);
CREATE INDEX IF NOT EXISTS ir_status_idx ON identity_records (status);
CREATE INDEX IF NOT EXISTS ir_evm_idx    ON identity_records (evm_address) WHERE evm_address IS NOT NULL;

-- history of role/status changes
CREATE TABLE IF NOT EXISTS identity_events (
  height          BIGINT      NOT NULL,
  address         TEXT        NOT NULL,
  event_type      TEXT        NOT NULL,            -- registered / role_changed / status_changed / revoked
  old_value       JSONB,
  new_value       JSONB,
  tx_hash         BYTEA,
  block_time      TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (height, address, event_type)
);
CREATE INDEX IF NOT EXISTS ie_addr_idx ON identity_events (address, height DESC);

-- ----------- x/audit ---------------------------------------------------------
CREATE TABLE IF NOT EXISTS audit_events (
  id              BIGINT      PRIMARY KEY,
  event_type      TEXT        NOT NULL,
  actor           TEXT        NOT NULL,
  data            JSONB,
  height          BIGINT      NOT NULL,
  tx_hash         BYTEA,
  block_time      TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS ae_actor_idx ON audit_events (actor, id DESC);
CREATE INDEX IF NOT EXISTS ae_type_idx  ON audit_events (event_type, id DESC);
CREATE INDEX IF NOT EXISTS ae_height_idx ON audit_events (height DESC);
CREATE INDEX IF NOT EXISTS ae_data_gin  ON audit_events USING GIN (data jsonb_path_ops);
