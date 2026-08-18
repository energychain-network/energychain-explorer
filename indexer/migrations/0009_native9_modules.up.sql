-- =============================================================================
-- 0009_native9_modules: structured tables for EnergyChain's 9 native modules
-- (identity, assethub, stableusd, rwatoken, offering, mincast, market,
--  automation, bridge). Each module gets a <module>_events activity log plus
-- state tables for entity detail pages. Legacy 22-module tables are retained
-- (they simply stop receiving writes) so existing views keep resolving.
-- =============================================================================

-- ----------------------------------------------------------------------------
-- identity (DID/KYC + sanctions + policy + audit)
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS identity_accounts (
  address         TEXT        PRIMARY KEY,
  did             TEXT        NOT NULL DEFAULT '',
  kyc_cleared     BOOLEAN     NOT NULL DEFAULT FALSE,
  accredited      BOOLEAN     NOT NULL DEFAULT FALSE,
  jurisdiction    TEXT        NOT NULL DEFAULT '',
  status          TEXT        NOT NULL DEFAULT '',
  registrar       TEXT        NOT NULL DEFAULT '',
  updated_height  BIGINT      NOT NULL DEFAULT 0,
  block_time      TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS identity_sanctions (
  address         TEXT        PRIMARY KEY,
  list_source     TEXT        NOT NULL DEFAULT '',
  reason          TEXT        NOT NULL DEFAULT '',
  active          BOOLEAN     NOT NULL DEFAULT TRUE,
  updated_height  BIGINT      NOT NULL DEFAULT 0,
  block_time      TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS identity_policies (
  id                 TEXT        PRIMARY KEY,
  owner              TEXT        NOT NULL DEFAULT '',
  description        TEXT        NOT NULL DEFAULT '',
  require_kyc        BOOLEAN     NOT NULL DEFAULT FALSE,
  require_accredited BOOLEAN     NOT NULL DEFAULT FALSE,
  deny_frozen        BOOLEAN     NOT NULL DEFAULT FALSE,
  paused             BOOLEAN     NOT NULL DEFAULT FALSE,
  updated_height     BIGINT      NOT NULL DEFAULT 0,
  block_time         TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS identity_registrars (
  address         TEXT        PRIMARY KEY,
  display_name    TEXT        NOT NULL DEFAULT '',
  added_by        TEXT        NOT NULL DEFAULT '',
  active          BOOLEAN     NOT NULL DEFAULT TRUE,
  updated_height  BIGINT      NOT NULL DEFAULT 0,
  block_time      TIMESTAMPTZ NOT NULL
);

-- legacy x/identity table (migration 0004) used a different schema with no
-- `subject` column; drop it so the native9 definition below is authoritative.
DROP TABLE IF EXISTS identity_events CASCADE;
CREATE TABLE IF NOT EXISTS identity_events (
  id          BIGSERIAL   PRIMARY KEY,
  event_type  TEXT        NOT NULL,
  action      TEXT        NOT NULL DEFAULT '',
  subject     TEXT        NOT NULL DEFAULT '',
  attrs       JSONB       NOT NULL DEFAULT '{}',
  height      BIGINT      NOT NULL,
  tx_hash     BYTEA,
  block_time  TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS identity_ev_type_idx    ON identity_events (event_type, height DESC);
CREATE INDEX IF NOT EXISTS identity_ev_subject_idx ON identity_events (subject, height DESC);

-- ----------------------------------------------------------------------------
-- assethub (device + meter + oracle + slash)
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS assethub_providers (
  address         TEXT        PRIMARY KEY,
  role            TEXT        NOT NULL DEFAULT '',
  display_name    TEXT        NOT NULL DEFAULT '',
  bond            NUMERIC(78,0),
  status          TEXT        NOT NULL DEFAULT '',
  updated_height  BIGINT      NOT NULL DEFAULT 0,
  block_time      TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS assethub_devices (
  id              TEXT        PRIMARY KEY,
  operator        TEXT        NOT NULL DEFAULT '',
  device_type     TEXT        NOT NULL DEFAULT '',
  jurisdiction    TEXT        NOT NULL DEFAULT '',
  status          TEXT        NOT NULL DEFAULT '',
  updated_height  BIGINT      NOT NULL DEFAULT 0,
  block_time      TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS ah_dev_operator_idx ON assethub_devices (operator);

CREATE TABLE IF NOT EXISTS assethub_readings (
  id                 BIGSERIAL   PRIMARY KEY,
  device_id          TEXT        NOT NULL DEFAULT '',
  provider           TEXT        NOT NULL DEFAULT '',
  period_start       BIGINT      NOT NULL DEFAULT 0,
  period_end         BIGINT      NOT NULL DEFAULT 0,
  unit               TEXT        NOT NULL DEFAULT '',
  iot_value          NUMERIC(78,0),
  operational_value  NUMERIC(78,0),
  verified           BOOLEAN     NOT NULL DEFAULT FALSE,
  height             BIGINT      NOT NULL,
  tx_hash            BYTEA,
  block_time         TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS ah_read_device_idx ON assethub_readings (device_id, height DESC);
CREATE INDEX IF NOT EXISTS ah_read_height_idx ON assethub_readings (height DESC);

CREATE TABLE IF NOT EXISTS assethub_topics (
  id              TEXT        PRIMARY KEY,
  description     TEXT        NOT NULL DEFAULT '',
  min_sources     BIGINT      NOT NULL DEFAULT 0,
  value           NUMERIC(78,0),
  source_count    BIGINT      NOT NULL DEFAULT 0,
  updated_height  BIGINT      NOT NULL DEFAULT 0,
  block_time      TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS assethub_events (
  id          BIGSERIAL   PRIMARY KEY,
  event_type  TEXT        NOT NULL,
  action      TEXT        NOT NULL DEFAULT '',
  subject     TEXT        NOT NULL DEFAULT '',
  attrs       JSONB       NOT NULL DEFAULT '{}',
  height      BIGINT      NOT NULL,
  tx_hash     BYTEA,
  block_time  TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS ah_ev_type_idx    ON assethub_events (event_type, height DESC);
CREATE INDEX IF NOT EXISTS ah_ev_subject_idx ON assethub_events (subject, height DESC);

-- ----------------------------------------------------------------------------
-- stableusd (multi-denom compliant stablecoin)
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS stableusd_denoms (
  id              TEXT        PRIMARY KEY,
  symbol          TEXT        NOT NULL DEFAULT '',
  decimals        BIGINT      NOT NULL DEFAULT 0,
  peg_currency    TEXT        NOT NULL DEFAULT '',
  admin           TEXT        NOT NULL DEFAULT '',
  status          TEXT        NOT NULL DEFAULT '',
  policy_id       TEXT        NOT NULL DEFAULT '',
  updated_height  BIGINT      NOT NULL DEFAULT 0,
  block_time      TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS stableusd_redemptions (
  id              TEXT        PRIMARY KEY,
  denom_id        TEXT        NOT NULL DEFAULT '',
  holder          TEXT        NOT NULL DEFAULT '',
  amount          NUMERIC(78,0),
  status          TEXT        NOT NULL DEFAULT '',
  memo            TEXT        NOT NULL DEFAULT '',
  created_height  BIGINT      NOT NULL DEFAULT 0,
  block_time      TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS su_redeem_holder_idx ON stableusd_redemptions (holder);

CREATE TABLE IF NOT EXISTS stableusd_events (
  id            BIGSERIAL   PRIMARY KEY,
  event_type    TEXT        NOT NULL,
  action        TEXT        NOT NULL DEFAULT '',
  denom         TEXT        NOT NULL DEFAULT '',
  account       TEXT        NOT NULL DEFAULT '',
  addr_from     TEXT        NOT NULL DEFAULT '',
  addr_to       TEXT        NOT NULL DEFAULT '',
  amount        NUMERIC(78,0),
  redemption_id TEXT        NOT NULL DEFAULT '',
  attrs         JSONB       NOT NULL DEFAULT '{}',
  height        BIGINT      NOT NULL,
  tx_hash       BYTEA,
  block_time    TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS su_ev_type_idx  ON stableusd_events (event_type, height DESC);
CREATE INDEX IF NOT EXISTS su_ev_denom_idx ON stableusd_events (denom, height DESC);
CREATE INDEX IF NOT EXISTS su_ev_to_idx    ON stableusd_events (addr_to, height DESC);
CREATE INDEX IF NOT EXISTS su_ev_from_idx  ON stableusd_events (addr_from, height DESC);

-- ----------------------------------------------------------------------------
-- rwatoken (compliant RWA token)
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS rwatoken_tokens (
  id               TEXT        PRIMARY KEY,
  symbol           TEXT        NOT NULL DEFAULT '',
  name             TEXT        NOT NULL DEFAULT '',
  admin            TEXT        NOT NULL DEFAULT '',
  asset_class      TEXT        NOT NULL DEFAULT '',
  decimals         BIGINT      NOT NULL DEFAULT 0,
  status           TEXT        NOT NULL DEFAULT '',
  settlement_denom TEXT        NOT NULL DEFAULT '',
  updated_height   BIGINT      NOT NULL DEFAULT 0,
  block_time       TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS rwatoken_distributions (
  id              TEXT        PRIMARY KEY,
  token_id        TEXT        NOT NULL DEFAULT '',
  snapshot_id     TEXT        NOT NULL DEFAULT '',
  total_amount    NUMERIC(78,0),
  created_height  BIGINT      NOT NULL DEFAULT 0,
  block_time      TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS rwa_dist_token_idx ON rwatoken_distributions (token_id);

CREATE TABLE IF NOT EXISTS rwatoken_redemptions (
  id              TEXT        PRIMARY KEY,
  token_id        TEXT        NOT NULL DEFAULT '',
  holder          TEXT        NOT NULL DEFAULT '',
  units           NUMERIC(78,0),
  payout          NUMERIC(78,0),
  status          TEXT        NOT NULL DEFAULT '',
  created_height  BIGINT      NOT NULL DEFAULT 0,
  block_time      TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS rwa_redeem_holder_idx ON rwatoken_redemptions (holder);

CREATE TABLE IF NOT EXISTS rwatoken_snapshots (
  id              TEXT        PRIMARY KEY,
  token_id        TEXT        NOT NULL DEFAULT '',
  total_supply    NUMERIC(78,0),
  created_height  BIGINT      NOT NULL DEFAULT 0,
  block_time      TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS rwa_snap_token_idx ON rwatoken_snapshots (token_id);

CREATE TABLE IF NOT EXISTS rwatoken_events (
  id          BIGSERIAL   PRIMARY KEY,
  event_type  TEXT        NOT NULL,
  action      TEXT        NOT NULL DEFAULT '',
  token_id    TEXT        NOT NULL DEFAULT '',
  account     TEXT        NOT NULL DEFAULT '',
  addr_from   TEXT        NOT NULL DEFAULT '',
  addr_to     TEXT        NOT NULL DEFAULT '',
  amount      NUMERIC(78,0),
  ref_id      TEXT        NOT NULL DEFAULT '',
  attrs       JSONB       NOT NULL DEFAULT '{}',
  height      BIGINT      NOT NULL,
  tx_hash     BYTEA,
  block_time  TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS rwa_ev_type_idx  ON rwatoken_events (event_type, height DESC);
CREATE INDEX IF NOT EXISTS rwa_ev_token_idx ON rwatoken_events (token_id, height DESC);

-- ----------------------------------------------------------------------------
-- offering (Initial RWA Offering)
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS offering_offerings (
  id              TEXT        PRIMARY KEY,
  token_id        TEXT        NOT NULL DEFAULT '',
  issuer          TEXT        NOT NULL DEFAULT '',
  unit_price      NUMERIC(78,0),
  soft_cap        NUMERIC(78,0),
  hard_cap        NUMERIC(78,0),
  raised          NUMERIC(78,0),
  status          TEXT        NOT NULL DEFAULT '',
  created_height  BIGINT      NOT NULL DEFAULT 0,
  updated_height  BIGINT      NOT NULL DEFAULT 0,
  block_time      TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS off_issuer_idx ON offering_offerings (issuer);

CREATE TABLE IF NOT EXISTS offering_subscriptions (
  offering_id     TEXT        NOT NULL,
  investor        TEXT        NOT NULL,
  contributed     NUMERIC(78,0),
  units           NUMERIC(78,0),
  updated_height  BIGINT      NOT NULL DEFAULT 0,
  block_time      TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (offering_id, investor)
);
CREATE INDEX IF NOT EXISTS off_sub_investor_idx ON offering_subscriptions (investor);

CREATE TABLE IF NOT EXISTS offering_events (
  id          BIGSERIAL   PRIMARY KEY,
  event_type  TEXT        NOT NULL,
  action      TEXT        NOT NULL DEFAULT '',
  offering_id TEXT        NOT NULL DEFAULT '',
  investor    TEXT        NOT NULL DEFAULT '',
  amount      NUMERIC(78,0),
  units       NUMERIC(78,0),
  status      TEXT        NOT NULL DEFAULT '',
  attrs       JSONB       NOT NULL DEFAULT '{}',
  height      BIGINT      NOT NULL,
  tx_hash     BYTEA,
  block_time  TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS off_ev_type_idx     ON offering_events (event_type, height DESC);
CREATE INDEX IF NOT EXISTS off_ev_offering_idx ON offering_events (offering_id, height DESC);

-- ----------------------------------------------------------------------------
-- mincast (dynamic floor-price market maker)
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS mincast_markets (
  id               TEXT        PRIMARY KEY,
  denom            TEXT        NOT NULL DEFAULT '',
  name             TEXT        NOT NULL DEFAULT '',
  admin            TEXT        NOT NULL DEFAULT '',
  settlement_denom TEXT        NOT NULL DEFAULT '',
  floor_price      NUMERIC(78,0),
  status           TEXT        NOT NULL DEFAULT '',
  updated_height   BIGINT      NOT NULL DEFAULT 0,
  block_time       TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS mincast_invests (
  id              TEXT        PRIMARY KEY,
  market_id       TEXT        NOT NULL DEFAULT '',
  investor        TEXT        NOT NULL DEFAULT '',
  principal_units NUMERIC(78,0),
  yield           NUMERIC(78,0),
  apy_bps         BIGINT      NOT NULL DEFAULT 0,
  status          TEXT        NOT NULL DEFAULT '',
  opened_height   BIGINT      NOT NULL DEFAULT 0,
  block_time      TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS mc_invest_investor_idx ON mincast_invests (investor);
CREATE INDEX IF NOT EXISTS mc_invest_market_idx   ON mincast_invests (market_id);

CREATE TABLE IF NOT EXISTS mincast_events (
  id          BIGSERIAL   PRIMARY KEY,
  event_type  TEXT        NOT NULL,
  action      TEXT        NOT NULL DEFAULT '',
  market_id   TEXT        NOT NULL DEFAULT '',
  account     TEXT        NOT NULL DEFAULT '',
  addr_from   TEXT        NOT NULL DEFAULT '',
  addr_to     TEXT        NOT NULL DEFAULT '',
  amount      NUMERIC(78,0),
  units       NUMERIC(78,0),
  invest_id   TEXT        NOT NULL DEFAULT '',
  attrs       JSONB       NOT NULL DEFAULT '{}',
  height      BIGINT      NOT NULL,
  tx_hash     BYTEA,
  block_time  TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS mc_ev_type_idx   ON mincast_events (event_type, height DESC);
CREATE INDEX IF NOT EXISTS mc_ev_market_idx ON mincast_events (market_id, height DESC);

-- ----------------------------------------------------------------------------
-- market (frequent batch auction FX matching)
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS market_markets (
  id                  TEXT        PRIMARY KEY,
  base_denom          TEXT        NOT NULL DEFAULT '',
  quote_denom         TEXT        NOT NULL DEFAULT '',
  fee_bps             BIGINT      NOT NULL DEFAULT 0,
  status              TEXT        NOT NULL DEFAULT '',
  last_clearing_price NUMERIC(78,0),
  updated_height      BIGINT      NOT NULL DEFAULT 0,
  block_time          TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS market_orders (
  id              TEXT        PRIMARY KEY,
  market_id       TEXT        NOT NULL DEFAULT '',
  owner           TEXT        NOT NULL DEFAULT '',
  side            TEXT        NOT NULL DEFAULT '',
  price           NUMERIC(78,0),
  quantity        NUMERIC(78,0),
  filled          NUMERIC(78,0),
  status          TEXT        NOT NULL DEFAULT '',
  created_height  BIGINT      NOT NULL DEFAULT 0,
  block_time      TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS mk_order_market_idx ON market_orders (market_id, id);
CREATE INDEX IF NOT EXISTS mk_order_owner_idx  ON market_orders (owner);

CREATE TABLE IF NOT EXISTS market_clears (
  id          BIGSERIAL   PRIMARY KEY,
  market_id   TEXT        NOT NULL DEFAULT '',
  price       NUMERIC(78,0),
  qty         NUMERIC(78,0),
  height      BIGINT      NOT NULL,
  block_time  TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS mk_clear_market_idx ON market_clears (market_id, height DESC);

CREATE TABLE IF NOT EXISTS market_events (
  id          BIGSERIAL   PRIMARY KEY,
  event_type  TEXT        NOT NULL,
  action      TEXT        NOT NULL DEFAULT '',
  market_id   TEXT        NOT NULL DEFAULT '',
  order_id    TEXT        NOT NULL DEFAULT '',
  owner       TEXT        NOT NULL DEFAULT '',
  side        TEXT        NOT NULL DEFAULT '',
  price       NUMERIC(78,0),
  qty         NUMERIC(78,0),
  attrs       JSONB       NOT NULL DEFAULT '{}',
  height      BIGINT      NOT NULL,
  tx_hash     BYTEA,
  block_time  TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS mk_ev_type_idx   ON market_events (event_type, height DESC);
CREATE INDEX IF NOT EXISTS mk_ev_market_idx ON market_events (market_id, height DESC);
CREATE INDEX IF NOT EXISTS mk_ev_owner_idx  ON market_events (owner, height DESC);

-- ----------------------------------------------------------------------------
-- automation (on-chain cron + streaming payments)
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS automation_schedules (
  id              TEXT        PRIMARY KEY,
  creator         TEXT        NOT NULL DEFAULT '',
  action_kind     TEXT        NOT NULL DEFAULT '',
  target_id       TEXT        NOT NULL DEFAULT '',
  next_run        BIGINT      NOT NULL DEFAULT 0,
  status          TEXT        NOT NULL DEFAULT '',
  runs_done       BIGINT      NOT NULL DEFAULT 0,
  updated_height  BIGINT      NOT NULL DEFAULT 0,
  block_time      TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS au_sched_creator_idx ON automation_schedules (creator);

CREATE TABLE IF NOT EXISTS automation_streams (
  id              TEXT        PRIMARY KEY,
  sender          TEXT        NOT NULL DEFAULT '',
  receiver        TEXT        NOT NULL DEFAULT '',
  denom           TEXT        NOT NULL DEFAULT '',
  deposit         NUMERIC(78,0),
  withdrawn       NUMERIC(78,0),
  status          TEXT        NOT NULL DEFAULT '',
  updated_height  BIGINT      NOT NULL DEFAULT 0,
  block_time      TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS au_stream_sender_idx   ON automation_streams (sender);
CREATE INDEX IF NOT EXISTS au_stream_receiver_idx ON automation_streams (receiver);

CREATE TABLE IF NOT EXISTS automation_events (
  id          BIGSERIAL   PRIMARY KEY,
  event_type  TEXT        NOT NULL,
  action      TEXT        NOT NULL DEFAULT '',
  schedule_id TEXT        NOT NULL DEFAULT '',
  stream_id   TEXT        NOT NULL DEFAULT '',
  addr_from   TEXT        NOT NULL DEFAULT '',
  addr_to     TEXT        NOT NULL DEFAULT '',
  amount      NUMERIC(78,0),
  status      TEXT        NOT NULL DEFAULT '',
  error       TEXT        NOT NULL DEFAULT '',
  attrs       JSONB       NOT NULL DEFAULT '{}',
  height      BIGINT      NOT NULL,
  tx_hash     BYTEA,
  block_time  TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS au_ev_type_idx     ON automation_events (event_type, height DESC);
CREATE INDEX IF NOT EXISTS au_ev_schedule_idx ON automation_events (schedule_id, height DESC);
CREATE INDEX IF NOT EXISTS au_ev_stream_idx   ON automation_events (stream_id, height DESC);

-- ----------------------------------------------------------------------------
-- bridge (threshold-signature cross-chain asset bridge)
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS bridge_chains (
  id              TEXT        PRIMARY KEY,
  name            TEXT        NOT NULL DEFAULT '',
  chain_ref       TEXT        NOT NULL DEFAULT '',
  threshold       BIGINT      NOT NULL DEFAULT 0,
  status          TEXT        NOT NULL DEFAULT '',
  updated_height  BIGINT      NOT NULL DEFAULT 0,
  block_time      TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS bridge_assets (
  id              TEXT        PRIMARY KEY,
  denom           TEXT        NOT NULL DEFAULT '',
  status          TEXT        NOT NULL DEFAULT '',
  updated_height  BIGINT      NOT NULL DEFAULT 0,
  block_time      TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS bridge_outbound (
  nonce           TEXT        PRIMARY KEY,
  sender          TEXT        NOT NULL DEFAULT '',
  asset_id        TEXT        NOT NULL DEFAULT '',
  amount          NUMERIC(78,0),
  dest_chain_id   TEXT        NOT NULL DEFAULT '',
  dest_addr       TEXT        NOT NULL DEFAULT '',
  created_height  BIGINT      NOT NULL DEFAULT 0,
  block_time      TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS br_out_sender_idx ON bridge_outbound (sender);

CREATE TABLE IF NOT EXISTS bridge_inbound (
  id              TEXT        PRIMARY KEY,
  src_chain_id    TEXT        NOT NULL DEFAULT '',
  src_nonce       TEXT        NOT NULL DEFAULT '',
  recipient       TEXT        NOT NULL DEFAULT '',
  asset_id        TEXT        NOT NULL DEFAULT '',
  amount          NUMERIC(78,0),
  status          TEXT        NOT NULL DEFAULT '',
  created_height  BIGINT      NOT NULL DEFAULT 0,
  block_time      TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS br_in_recipient_idx ON bridge_inbound (recipient);

CREATE TABLE IF NOT EXISTS bridge_events (
  id          BIGSERIAL   PRIMARY KEY,
  event_type  TEXT        NOT NULL,
  action      TEXT        NOT NULL DEFAULT '',
  chain_id    TEXT        NOT NULL DEFAULT '',
  asset_id    TEXT        NOT NULL DEFAULT '',
  nonce       TEXT        NOT NULL DEFAULT '',
  inbound_id  TEXT        NOT NULL DEFAULT '',
  attestor    TEXT        NOT NULL DEFAULT '',
  amount      NUMERIC(78,0),
  status      TEXT        NOT NULL DEFAULT '',
  attrs       JSONB       NOT NULL DEFAULT '{}',
  height      BIGINT      NOT NULL,
  tx_hash     BYTEA,
  block_time  TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS br_ev_type_idx  ON bridge_events (event_type, height DESC);
CREATE INDEX IF NOT EXISTS br_ev_chain_idx ON bridge_events (chain_id, height DESC);

-- ----------------------------------------------------------------------------
-- 24h activity counters for the 9 native modules (replaces the old view)
-- ----------------------------------------------------------------------------
DROP MATERIALIZED VIEW IF EXISTS mv_module_activity_24h;
CREATE MATERIALIZED VIEW mv_module_activity_24h AS
SELECT
  (SELECT count(*) FROM identity_events   WHERE block_time > now() - interval '24 hours') AS identity_events_24h,
  (SELECT count(*) FROM assethub_events   WHERE block_time > now() - interval '24 hours') AS assethub_events_24h,
  (SELECT count(*) FROM assethub_readings WHERE block_time > now() - interval '24 hours') AS assethub_readings_24h,
  (SELECT count(*) FROM stableusd_events  WHERE block_time > now() - interval '24 hours') AS stableusd_events_24h,
  (SELECT count(*) FROM rwatoken_events   WHERE block_time > now() - interval '24 hours') AS rwatoken_events_24h,
  (SELECT count(*) FROM offering_events   WHERE block_time > now() - interval '24 hours') AS offering_events_24h,
  (SELECT count(*) FROM mincast_events    WHERE block_time > now() - interval '24 hours') AS mincast_events_24h,
  (SELECT count(*) FROM market_events     WHERE block_time > now() - interval '24 hours') AS market_events_24h,
  (SELECT count(*) FROM market_clears     WHERE block_time > now() - interval '24 hours') AS market_clears_24h,
  (SELECT count(*) FROM automation_events WHERE block_time > now() - interval '24 hours') AS automation_events_24h,
  (SELECT count(*) FROM bridge_events     WHERE block_time > now() - interval '24 hours') AS bridge_events_24h;
