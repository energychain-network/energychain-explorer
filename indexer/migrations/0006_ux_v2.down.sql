-- Roll back the extended overview view back to its 0005 shape; signature
-- dictionaries are kept (they're additive and harmless).
DROP MATERIALIZED VIEW IF EXISTS mv_24h_overview;

CREATE MATERIALIZED VIEW mv_24h_overview AS
SELECT
  (SELECT max(height) FROM blocks)                                              AS latest_height,
  (SELECT block_time FROM blocks ORDER BY height DESC LIMIT 1)                  AS latest_block_time,
  (SELECT count(*) FROM blocks WHERE block_time > now() - interval '24 hours')  AS blocks_24h,
  (SELECT count(*) FROM cosmos_txs WHERE block_time > now() - interval '24 hours') AS cosmos_txs_24h,
  (SELECT count(*) FROM evm_txs    WHERE block_time > now() - interval '24 hours') AS evm_txs_24h,
  (SELECT count(*) FROM token_transfers WHERE block_time > now() - interval '24 hours') AS token_transfers_24h,
  (SELECT count(*) FROM energy_records WHERE block_time > now() - interval '24 hours')  AS energy_records_24h,
  (SELECT count(*) FROM validators WHERE status = 'BOND_STATUS_BONDED' AND NOT jailed)  AS active_validators,
  (SELECT sum(voting_power) FROM validators WHERE status = 'BOND_STATUS_BONDED' AND NOT jailed) AS total_voting_power;
