-- =============================================================================
-- 0005_stats: rolling stats + helpers used by /stats and the homepage.
-- =============================================================================

-- per-minute aggregate of throughput / gas / size.
-- avg_block_interval_s is computed from a window-derived gap then averaged in
-- the outer SELECT (PG forbids window calls inside aggregates directly).
CREATE MATERIALIZED VIEW IF NOT EXISTS mv_minute_stats AS
SELECT minute,
       count(*)            AS blocks,
       sum(num_txs)        AS txs,
       sum(total_gas_used) AS gas_used,
       sum(size_bytes)     AS size_bytes,
       avg(gap_s)          AS avg_block_interval_s
FROM (
  SELECT date_trunc('minute', block_time) AS minute,
         num_txs, total_gas_used, size_bytes,
         EXTRACT(EPOCH FROM (block_time - lag(block_time) OVER (ORDER BY height))) AS gap_s
    FROM blocks
) s
GROUP BY 1;
CREATE UNIQUE INDEX IF NOT EXISTS mv_minute_stats_idx ON mv_minute_stats (minute);

-- 24h rolling counters surfaced on the homepage. Refreshed every 60s by the indexer.
CREATE MATERIALIZED VIEW IF NOT EXISTS mv_24h_overview AS
SELECT
  (SELECT max(height) FROM blocks)                                          AS latest_height,
  (SELECT block_time FROM blocks ORDER BY height DESC LIMIT 1)              AS latest_block_time,
  (SELECT count(*) FROM blocks WHERE block_time > now() - interval '24 hours') AS blocks_24h,
  (SELECT count(*) FROM cosmos_txs WHERE block_time > now() - interval '24 hours') AS cosmos_txs_24h,
  (SELECT count(*) FROM evm_txs WHERE block_time > now() - interval '24 hours')    AS evm_txs_24h,
  (SELECT count(*) FROM token_transfers WHERE block_time > now() - interval '24 hours') AS token_transfers_24h,
  (SELECT count(*) FROM energy_records WHERE block_time > now() - interval '24 hours') AS energy_records_24h,
  (SELECT count(*) FROM validators WHERE status = 'BOND_STATUS_BONDED' AND NOT jailed) AS active_validators,
  (SELECT sum(voting_power) FROM validators WHERE status = 'BOND_STATUS_BONDED' AND NOT jailed) AS total_voting_power;
-- non-unique single-row materialized view; refresh with REFRESH MATERIALIZED VIEW CONCURRENTLY mv_24h_overview;
-- since it has no unique index, fall back to non-concurrent refresh (kept lean).

-- helper view for "latest N blocks" used everywhere.
CREATE OR REPLACE VIEW v_latest_blocks AS
SELECT b.height, b.hash, b.proposer_addr, b.block_time, b.num_txs,
       b.total_gas_used, b.size_bytes,
       v.moniker AS proposer_moniker, v.operator_addr AS proposer_operator
FROM blocks b
LEFT JOIN validators v ON v.cons_addr = b.proposer_addr
ORDER BY b.height DESC;

-- helper view: a unified "txs feed" combining cosmos + evm txs (for landing page).
CREATE OR REPLACE VIEW v_unified_txs AS
SELECT 'cosmos'::text AS kind, height, tx_index, encode(hash, 'hex') AS hash,
       block_time, NULLIF(msg_types[1], '') AS label, code AS status
FROM cosmos_txs
UNION ALL
SELECT 'evm'::text AS kind, height, tx_index, encode(hash, 'hex') AS hash,
       block_time, NULL AS label, status
FROM evm_txs;
