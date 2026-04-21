-- =============================================================================
-- 0099_partitions: helper that creates the *next* partition for every
-- height-partitioned table. Run periodically (e.g. cron daily).
--
-- Each partition holds 100k blocks (≈ 3.5 days at 3s blocks). At cleanup time,
-- DETACH old partitions and move them to cold storage (s3 dump + drop).
-- =============================================================================

CREATE OR REPLACE FUNCTION ensure_height_partition(parent regclass, start_h bigint)
RETURNS void LANGUAGE plpgsql AS $$
DECLARE
  end_h bigint := start_h + 100000;
  pname text := format('%s_h%s', split_part(parent::text, '.', -1), start_h);
BEGIN
  EXECUTE format(
    'CREATE TABLE IF NOT EXISTS %I PARTITION OF %s FOR VALUES FROM (%s) TO (%s)',
    pname, parent, start_h, end_h
  );
END
$$;

-- Provision the first ten partitions (heights 0 .. 1_000_000) for every table.
DO $$
DECLARE
  parents regclass[] := ARRAY[
    'blocks'::regclass,
    'cosmos_txs'::regclass,
    'cosmos_messages'::regclass,
    'evm_txs'::regclass,
    'evm_logs'::regclass,
    'evm_internal_txs'::regclass,
    'token_transfers'::regclass,
    'validator_signatures'::regclass,
    'oracle_data'::regclass
  ];
  p regclass;
  i bigint;
BEGIN
  FOREACH p IN ARRAY parents LOOP
    FOR i IN 0..9 LOOP
      PERFORM ensure_height_partition(p, i * 100000);
    END LOOP;
  END LOOP;
END
$$;
