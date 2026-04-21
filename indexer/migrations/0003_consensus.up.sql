-- =============================================================================
-- 0003_consensus: validators, signatures (uptime), staking, gov, IBC
-- =============================================================================

CREATE TABLE IF NOT EXISTS validators (
  operator_addr     TEXT        PRIMARY KEY,        -- bech32 valoper
  cons_addr         BYTEA       NOT NULL,           -- 20-byte cons addr (hex inside)
  cons_pubkey       BYTEA       NOT NULL,
  account_addr      TEXT        NOT NULL,           -- bech32 self delegator
  moniker           TEXT,
  identity          TEXT,                           -- keybase id
  website           TEXT,
  details           TEXT,
  security_contact  TEXT,
  commission_rate   NUMERIC(20,18) NOT NULL DEFAULT 0,
  commission_max    NUMERIC(20,18) NOT NULL DEFAULT 0,
  commission_change NUMERIC(20,18) NOT NULL DEFAULT 0,
  min_self_deleg    NUMERIC(78,0)  NOT NULL DEFAULT 0,
  status            TEXT        NOT NULL,            -- bonded/unbonded/unbonding/jailed
  jailed            BOOLEAN     NOT NULL DEFAULT false,
  voting_power      NUMERIC(78,0) NOT NULL DEFAULT 0,
  delegator_shares  NUMERIC(78,18) NOT NULL DEFAULT 0,
  updated_height    BIGINT      NOT NULL,
  updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS validators_cons_idx ON validators (cons_addr);
CREATE INDEX IF NOT EXISTS validators_status_idx      ON validators (status, voting_power DESC);
CREATE INDEX IF NOT EXISTS validators_moniker_trgm    ON validators USING GIN (moniker gin_trgm_ops);

-- signing window for uptime calc — only keeps the most recent N blocks (cron prunes).
CREATE TABLE IF NOT EXISTS validator_signatures (
  height          BIGINT      NOT NULL,
  cons_addr       BYTEA       NOT NULL,
  signed          BOOLEAN     NOT NULL,
  block_time      TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (height, cons_addr)
) PARTITION BY RANGE (height);

CREATE INDEX IF NOT EXISTS valsig_cons_idx ON validator_signatures (cons_addr, height DESC);
CREATE TABLE IF NOT EXISTS validator_signatures_default PARTITION OF validator_signatures DEFAULT;

-- Slashing infractions.
CREATE TABLE IF NOT EXISTS slashing_events (
  height          BIGINT      NOT NULL,
  cons_addr       BYTEA       NOT NULL,
  reason          TEXT        NOT NULL,            -- double_sign / missed_blocks / liveness
  power           NUMERIC(78,0),
  burned          NUMERIC(78,0),
  jailed          BOOLEAN     NOT NULL DEFAULT false,
  PRIMARY KEY (height, cons_addr, reason)
);

-- Delegations / unbondings / redelegations (snapshots refreshed on relevant events).
CREATE TABLE IF NOT EXISTS delegations (
  delegator       TEXT        NOT NULL,
  validator       TEXT        NOT NULL,
  shares          NUMERIC(78,18) NOT NULL DEFAULT 0,
  amount          NUMERIC(78,0) NOT NULL DEFAULT 0,
  updated_height  BIGINT      NOT NULL,
  PRIMARY KEY (delegator, validator)
);
CREATE INDEX IF NOT EXISTS deleg_validator_idx ON delegations (validator);

CREATE TABLE IF NOT EXISTS unbonding_entries (
  delegator       TEXT        NOT NULL,
  validator       TEXT        NOT NULL,
  creation_height BIGINT      NOT NULL,
  completion_time TIMESTAMPTZ NOT NULL,
  initial_balance NUMERIC(78,0) NOT NULL,
  balance         NUMERIC(78,0) NOT NULL,
  PRIMARY KEY (delegator, validator, creation_height)
);

-- Governance proposals + votes.
CREATE TABLE IF NOT EXISTS gov_proposals (
  proposal_id     BIGINT      PRIMARY KEY,
  proposer        TEXT,
  title           TEXT        NOT NULL,
  summary         TEXT,
  status          TEXT        NOT NULL,            -- deposit_period / voting_period / passed / rejected / failed
  msgs            JSONB       NOT NULL,
  submit_time     TIMESTAMPTZ,
  deposit_end     TIMESTAMPTZ,
  voting_start    TIMESTAMPTZ,
  voting_end      TIMESTAMPTZ,
  total_deposit   NUMERIC(78,0) NOT NULL DEFAULT 0,
  yes             NUMERIC(78,0) NOT NULL DEFAULT 0,
  no              NUMERIC(78,0) NOT NULL DEFAULT 0,
  no_with_veto    NUMERIC(78,0) NOT NULL DEFAULT 0,
  abstain         NUMERIC(78,0) NOT NULL DEFAULT 0,
  updated_height  BIGINT      NOT NULL
);
CREATE INDEX IF NOT EXISTS gov_proposals_status_idx ON gov_proposals (status, voting_end DESC);

CREATE TABLE IF NOT EXISTS gov_votes (
  proposal_id     BIGINT      NOT NULL,
  voter           TEXT        NOT NULL,
  options         JSONB       NOT NULL,            -- weighted votes
  height          BIGINT      NOT NULL,
  PRIMARY KEY (proposal_id, voter)
);

-- IBC channels + transfer packets.
CREATE TABLE IF NOT EXISTS ibc_channels (
  channel_id      TEXT        NOT NULL,
  port_id         TEXT        NOT NULL,
  state           TEXT        NOT NULL,
  counterparty_channel TEXT,
  counterparty_port    TEXT,
  connection_id   TEXT,
  client_id       TEXT,
  counterparty_chain_id TEXT,
  updated_height  BIGINT      NOT NULL,
  PRIMARY KEY (port_id, channel_id)
);

CREATE TABLE IF NOT EXISTS ibc_transfers (
  height          BIGINT      NOT NULL,
  tx_hash         BYTEA       NOT NULL,
  sequence        BIGINT      NOT NULL,
  src_channel     TEXT        NOT NULL,
  src_port        TEXT        NOT NULL,
  dst_channel     TEXT,
  dst_port        TEXT,
  sender          TEXT,
  receiver        TEXT,
  denom           TEXT,
  amount          NUMERIC(78,0),
  status          TEXT        NOT NULL,           -- sent / received / acknowledged / timeout
  block_time      TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (src_port, src_channel, sequence)
);
CREATE INDEX IF NOT EXISTS ibc_transfers_height_idx ON ibc_transfers (height DESC);
CREATE INDEX IF NOT EXISTS ibc_transfers_sender_idx ON ibc_transfers (sender);
CREATE INDEX IF NOT EXISTS ibc_transfers_receiver_idx ON ibc_transfers (receiver);

-- Native account balances cache (computed on demand from bank module + cached).
CREATE TABLE IF NOT EXISTS account_balances (
  address         TEXT        NOT NULL,            -- bech32
  evm_address     BYTEA,                           -- 0x mirror (when known)
  denom           TEXT        NOT NULL,
  amount          NUMERIC(78,0) NOT NULL DEFAULT 0,
  updated_height  BIGINT      NOT NULL,
  PRIMARY KEY (address, denom)
);
CREATE INDEX IF NOT EXISTS ab_evm_idx ON account_balances (evm_address) WHERE evm_address IS NOT NULL;
