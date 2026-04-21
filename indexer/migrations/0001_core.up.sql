-- =============================================================================
-- 0001_core: chain-agnostic core tables (blocks, cosmos txs, messages, events)
-- =============================================================================

-- Indexer's own progress / health.
CREATE TABLE IF NOT EXISTS indexer_state (
  id              SMALLINT PRIMARY KEY DEFAULT 1,
  last_height     BIGINT NOT NULL DEFAULT 0,
  last_hash       BYTEA,
  last_updated    TIMESTAMPTZ NOT NULL DEFAULT now(),
  CHECK (id = 1)
);
INSERT INTO indexer_state (id) VALUES (1) ON CONFLICT DO NOTHING;

-- ----------------------------------------------------------------------------
-- Blocks. One row per CometBFT block. Partitioned by height range so we can
-- detach old partitions for cold archival.
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS blocks (
  height            BIGINT      NOT NULL,
  hash              BYTEA       NOT NULL,
  parent_hash       BYTEA,
  proposer_addr     BYTEA       NOT NULL,         -- consensus address (20 byte)
  block_time        TIMESTAMPTZ NOT NULL,
  num_txs           INTEGER     NOT NULL,
  total_gas_used    BIGINT      NOT NULL DEFAULT 0,
  total_gas_wanted  BIGINT      NOT NULL DEFAULT 0,
  size_bytes        INTEGER     NOT NULL DEFAULT 0,
  app_hash          BYTEA       NOT NULL,
  data_hash         BYTEA,
  PRIMARY KEY (height)
) PARTITION BY RANGE (height);

CREATE INDEX IF NOT EXISTS blocks_time_brin ON blocks USING BRIN (block_time);
CREATE INDEX IF NOT EXISTS blocks_proposer_idx ON blocks (proposer_addr, height DESC);
-- Note: PG forbids a global UNIQUE on a partitioned table unless it includes
-- the partition key. We keep it as a plain index — hash collisions are not
-- physically possible and the indexer's INSERTs are dedup'd by (height, hash).
CREATE INDEX IF NOT EXISTS blocks_hash_idx ON blocks (hash);

-- Default partition catches anything not pre-created. Operators should run
-- 0099_partitions.sql periodically (or auto via a cron) to add concrete ranges.
CREATE TABLE IF NOT EXISTS blocks_default PARTITION OF blocks DEFAULT;

-- ----------------------------------------------------------------------------
-- Cosmos transactions (one row per Tx in a block). Same partition strategy.
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS cosmos_txs (
  hash            BYTEA       NOT NULL,            -- 32 bytes
  height          BIGINT      NOT NULL,
  tx_index        INTEGER     NOT NULL,            -- index within block
  block_time      TIMESTAMPTZ NOT NULL,
  code            INTEGER     NOT NULL,            -- 0 = success
  codespace       TEXT,
  gas_wanted      BIGINT      NOT NULL,
  gas_used        BIGINT      NOT NULL,
  fee_amount      NUMERIC(78,0) NOT NULL DEFAULT 0,
  fee_denom       TEXT,
  fee_payer       TEXT,
  fee_granter     TEXT,
  memo            TEXT,
  raw_log         TEXT,
  signers         TEXT[]      NOT NULL DEFAULT '{}',
  msg_types       TEXT[]      NOT NULL DEFAULT '{}',
  events          JSONB       NOT NULL DEFAULT '[]'::jsonb,
  PRIMARY KEY (height, hash)
) PARTITION BY RANGE (height);

CREATE INDEX IF NOT EXISTS cosmos_txs_height_idx     ON cosmos_txs (height DESC);
CREATE INDEX IF NOT EXISTS cosmos_txs_signers_gin    ON cosmos_txs USING GIN (signers);
CREATE INDEX IF NOT EXISTS cosmos_txs_msgtypes_gin   ON cosmos_txs USING GIN (msg_types);
CREATE INDEX IF NOT EXISTS cosmos_txs_events_gin     ON cosmos_txs USING GIN (events jsonb_path_ops);
CREATE INDEX IF NOT EXISTS cosmos_txs_time_brin      ON cosmos_txs USING BRIN (block_time);
CREATE INDEX IF NOT EXISTS cosmos_txs_hash_idx ON cosmos_txs (hash);

CREATE TABLE IF NOT EXISTS cosmos_txs_default PARTITION OF cosmos_txs DEFAULT;

-- ----------------------------------------------------------------------------
-- Cosmos messages (one row per sdk.Msg inside a tx). Decoded value JSON.
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS cosmos_messages (
  height          BIGINT      NOT NULL,
  tx_hash         BYTEA       NOT NULL,
  msg_index       INTEGER     NOT NULL,
  msg_type        TEXT        NOT NULL,
  signer          TEXT,
  value           JSONB       NOT NULL DEFAULT '{}'::jsonb,
  PRIMARY KEY (height, tx_hash, msg_index)
) PARTITION BY RANGE (height);

CREATE INDEX IF NOT EXISTS cosmos_messages_signer_idx  ON cosmos_messages (signer, height DESC);
CREATE INDEX IF NOT EXISTS cosmos_messages_type_idx    ON cosmos_messages (msg_type, height DESC);
CREATE INDEX IF NOT EXISTS cosmos_messages_value_gin   ON cosmos_messages USING GIN (value jsonb_path_ops);

CREATE TABLE IF NOT EXISTS cosmos_messages_default PARTITION OF cosmos_messages DEFAULT;
