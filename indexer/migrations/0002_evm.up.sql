-- =============================================================================
-- 0002_evm: EVM-side tables — txs, logs, internal txs, token transfers/holders
-- =============================================================================

-- EVM transactions, one row per ethTx. EVM block number == Cosmos height.
CREATE TABLE IF NOT EXISTS evm_txs (
  hash            BYTEA       NOT NULL,           -- 32 bytes (0x...)
  height          BIGINT      NOT NULL,
  tx_index        INTEGER     NOT NULL,
  block_time      TIMESTAMPTZ NOT NULL,
  from_addr       BYTEA       NOT NULL,           -- 20 bytes
  to_addr         BYTEA,                          -- nil for contract creation
  contract_addr   BYTEA,                          -- set on creation
  value           NUMERIC(78,0) NOT NULL DEFAULT 0,
  gas_limit       BIGINT      NOT NULL,
  gas_used        BIGINT      NOT NULL,
  gas_price       NUMERIC(78,0),
  max_fee_per_gas NUMERIC(78,0),
  max_prio_fee    NUMERIC(78,0),
  nonce           BIGINT      NOT NULL,
  status          SMALLINT    NOT NULL,           -- 1 success, 0 fail
  tx_type         SMALLINT    NOT NULL,           -- 0 legacy, 1 access list, 2 1559
  input           BYTEA       NOT NULL,
  method_id       BYTEA,                          -- first 4 bytes of input, NULL if value-only
  error           TEXT,                           -- revert reason if any
  PRIMARY KEY (height, hash)
) PARTITION BY RANGE (height);

CREATE INDEX IF NOT EXISTS evm_txs_height_idx     ON evm_txs (height DESC, tx_index);
CREATE INDEX IF NOT EXISTS evm_txs_from_idx       ON evm_txs (from_addr, height DESC);
CREATE INDEX IF NOT EXISTS evm_txs_to_idx         ON evm_txs (to_addr, height DESC) WHERE to_addr IS NOT NULL;
CREATE INDEX IF NOT EXISTS evm_txs_contract_idx   ON evm_txs (contract_addr) WHERE contract_addr IS NOT NULL;
CREATE INDEX IF NOT EXISTS evm_txs_method_idx     ON evm_txs (method_id, height DESC) WHERE method_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS evm_txs_time_brin      ON evm_txs USING BRIN (block_time);
CREATE INDEX IF NOT EXISTS evm_txs_hash_idx ON evm_txs (hash);

CREATE TABLE IF NOT EXISTS evm_txs_default PARTITION OF evm_txs DEFAULT;

-- EVM logs (each topic split into its own column for fast filtering).
CREATE TABLE IF NOT EXISTS evm_logs (
  height          BIGINT      NOT NULL,
  tx_hash         BYTEA       NOT NULL,
  log_index       INTEGER     NOT NULL,
  address         BYTEA       NOT NULL,
  topic0          BYTEA,
  topic1          BYTEA,
  topic2          BYTEA,
  topic3          BYTEA,
  data            BYTEA       NOT NULL,
  block_time      TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (height, tx_hash, log_index)
) PARTITION BY RANGE (height);

CREATE INDEX IF NOT EXISTS evm_logs_addr_topic0_idx ON evm_logs (address, topic0, height DESC);
CREATE INDEX IF NOT EXISTS evm_logs_topic0_idx      ON evm_logs (topic0, height DESC) WHERE topic0 IS NOT NULL;
CREATE INDEX IF NOT EXISTS evm_logs_height_idx      ON evm_logs (height DESC);

CREATE TABLE IF NOT EXISTS evm_logs_default PARTITION OF evm_logs DEFAULT;

-- Internal transactions (call traces). Optional — controlled by INDEXER_TRACE_ENABLED.
CREATE TABLE IF NOT EXISTS evm_internal_txs (
  height          BIGINT      NOT NULL,
  tx_hash         BYTEA       NOT NULL,
  trace_address   INTEGER[]   NOT NULL,           -- e.g. {0,1,2}
  call_type       TEXT        NOT NULL,           -- call/staticcall/delegatecall/create/suicide
  from_addr       BYTEA       NOT NULL,
  to_addr         BYTEA,
  value           NUMERIC(78,0) NOT NULL DEFAULT 0,
  gas             BIGINT,
  gas_used        BIGINT,
  input           BYTEA,
  output          BYTEA,
  error           TEXT,
  PRIMARY KEY (height, tx_hash, trace_address)
) PARTITION BY RANGE (height);

CREATE INDEX IF NOT EXISTS evm_itx_from_idx ON evm_internal_txs (from_addr, height DESC);
CREATE INDEX IF NOT EXISTS evm_itx_to_idx   ON evm_internal_txs (to_addr, height DESC) WHERE to_addr IS NOT NULL;

CREATE TABLE IF NOT EXISTS evm_internal_txs_default PARTITION OF evm_internal_txs DEFAULT;

-- ----------------------------------------------------------------------------
-- Token registry + transfers + holder balances. Derived from logs.
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS tokens (
  contract        BYTEA       PRIMARY KEY,
  type            TEXT        NOT NULL,            -- erc20 / erc721 / erc1155
  name            TEXT,
  symbol          TEXT,
  decimals        SMALLINT,
  total_supply    NUMERIC(78,0),
  holders         BIGINT      NOT NULL DEFAULT 0,
  transfers_count BIGINT      NOT NULL DEFAULT 0,
  metadata        JSONB,
  first_seen      BIGINT      NOT NULL,            -- height
  updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS tokens_type_idx       ON tokens (type, transfers_count DESC);
CREATE INDEX IF NOT EXISTS tokens_symbol_trgm    ON tokens USING GIN (symbol gin_trgm_ops);
CREATE INDEX IF NOT EXISTS tokens_name_trgm      ON tokens USING GIN (name gin_trgm_ops);

CREATE TABLE IF NOT EXISTS token_transfers (
  height          BIGINT      NOT NULL,
  tx_hash         BYTEA       NOT NULL,
  log_index       INTEGER     NOT NULL,
  contract        BYTEA       NOT NULL,
  from_addr       BYTEA       NOT NULL,
  to_addr         BYTEA       NOT NULL,
  amount          NUMERIC(78,0) NOT NULL DEFAULT 0,  -- ERC20 amount or ERC1155 value
  token_id        NUMERIC(78,0),                     -- ERC721/ERC1155
  block_time      TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (height, tx_hash, log_index)
) PARTITION BY RANGE (height);

CREATE INDEX IF NOT EXISTS tt_contract_idx  ON token_transfers (contract, height DESC);
CREATE INDEX IF NOT EXISTS tt_from_idx      ON token_transfers (from_addr, height DESC);
CREATE INDEX IF NOT EXISTS tt_to_idx        ON token_transfers (to_addr, height DESC);

CREATE TABLE IF NOT EXISTS token_transfers_default PARTITION OF token_transfers DEFAULT;

-- holder snapshots — maintained incrementally by the indexer.
CREATE TABLE IF NOT EXISTS token_holders (
  contract        BYTEA       NOT NULL,
  holder          BYTEA       NOT NULL,
  balance         NUMERIC(78,0) NOT NULL DEFAULT 0,
  token_id        NUMERIC(78,0) NOT NULL DEFAULT 0,  -- 0 for ERC20; per-id for 721/1155
  updated_height  BIGINT      NOT NULL,
  PRIMARY KEY (contract, holder, token_id)
);
CREATE INDEX IF NOT EXISTS th_top_holders_idx ON token_holders (contract, balance DESC) WHERE balance > 0;
CREATE INDEX IF NOT EXISTS th_holder_idx      ON token_holders (holder);

-- Verified contracts (filled by verifier service).
CREATE TABLE IF NOT EXISTS verified_contracts (
  address           BYTEA       PRIMARY KEY,
  name              TEXT        NOT NULL,
  compiler_version  TEXT        NOT NULL,
  optimizer_enabled BOOLEAN     NOT NULL,
  optimizer_runs    INTEGER,
  evm_version       TEXT,
  license           TEXT,
  source            JSONB       NOT NULL,           -- standard json input or single
  abi               JSONB       NOT NULL,
  constructor_args  BYTEA,
  verified_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
  verified_via      TEXT        NOT NULL DEFAULT 'native'  -- native/sourcify/etherscan-import
);
CREATE INDEX IF NOT EXISTS vc_name_trgm ON verified_contracts USING GIN (name gin_trgm_ops);

-- 4byte signatures dictionary (seeded + crowd-extended).
CREATE TABLE IF NOT EXISTS evm_method_signatures (
  selector        BYTEA       NOT NULL,            -- 4 bytes
  signature       TEXT        NOT NULL,            -- e.g. "transfer(address,uint256)"
  PRIMARY KEY (selector, signature)
);
CREATE INDEX IF NOT EXISTS ems_selector_idx ON evm_method_signatures (selector);

CREATE TABLE IF NOT EXISTS evm_event_signatures (
  topic0          BYTEA       NOT NULL,            -- 32 bytes
  signature       TEXT        NOT NULL,
  PRIMARY KEY (topic0, signature)
);
