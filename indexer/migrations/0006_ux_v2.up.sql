-- =============================================================================
-- 0006_ux_v2: extend mv_24h_overview with lifetime + health metrics; seed the
-- evm_method_signatures dictionary with the most common ERC-20 / Uniswap-v2 /
-- WETH / Multicall selectors so the API can label EVM txs without round-tripping
-- to a third-party 4byte service.
--
-- Backwards compatible:
--   - mv_24h_overview keeps every column it had; new columns are appended.
--   - existing API/store readers can continue to scan a prefix of columns.
-- =============================================================================

-- ---- mv_24h_overview rebuild ------------------------------------------------
DROP MATERIALIZED VIEW IF EXISTS mv_24h_overview;

CREATE MATERIALIZED VIEW mv_24h_overview AS
SELECT
  -- existing columns (order preserved so REFRESH-only deploys work)
  (SELECT max(height) FROM blocks)                                              AS latest_height,
  (SELECT block_time FROM blocks ORDER BY height DESC LIMIT 1)                  AS latest_block_time,
  (SELECT count(*) FROM blocks WHERE block_time > now() - interval '24 hours')  AS blocks_24h,
  (SELECT count(*) FROM cosmos_txs WHERE block_time > now() - interval '24 hours') AS cosmos_txs_24h,
  (SELECT count(*) FROM evm_txs    WHERE block_time > now() - interval '24 hours') AS evm_txs_24h,
  (SELECT count(*) FROM token_transfers WHERE block_time > now() - interval '24 hours') AS token_transfers_24h,
  (SELECT count(*) FROM energy_records WHERE block_time > now() - interval '24 hours')  AS energy_records_24h,
  (SELECT count(*) FROM validators WHERE status = 'BOND_STATUS_BONDED' AND NOT jailed)  AS active_validators,
  (SELECT sum(voting_power) FROM validators WHERE status = 'BOND_STATUS_BONDED' AND NOT jailed) AS total_voting_power,

  -- NEW: lifetime tx counters (cheap on a few-hundred-k row partitioned table;
  -- view is refreshed every 60s by the indexer so query cost is amortised).
  (SELECT count(*) FROM cosmos_txs)               AS total_cosmos_txs,
  (SELECT count(*) FROM evm_txs)                  AS total_evm_txs,

  -- NEW: lifetime contract count = every successful contract-creation tx.
  (SELECT count(*) FROM evm_txs WHERE contract_addr IS NOT NULL) AS total_contracts,

  -- NEW: distinct addresses ever seen with a non-zero balance write. Cheap
  -- because account_balances is small (~addresses, not tx count).
  (SELECT count(DISTINCT address) FROM account_balances) AS total_addresses,

  -- NEW: spot gas-price = avg of last 5 min of EVM txs that paid gas.
  (SELECT avg(gas_price)::numeric
     FROM evm_txs
    WHERE block_time > now() - interval '5 minutes'
      AND gas_price IS NOT NULL) AS current_gas_price_wei,

  -- NEW: average signers per block over the last 100 blocks. Rendered on the
  -- homepage as "5.97 / 6 ✅" so an operator can spot a quiet validator at a
  -- glance.
  (SELECT count(*) FILTER (WHERE signed)::float8 / NULLIF(count(DISTINCT height),0)
     FROM validator_signatures
    WHERE height > GREATEST(0, (SELECT coalesce(max(height),0) FROM blocks) - 100)
  ) AS avg_signers_per_block_100;

-- materialised view has no PK so refreshes use the non-CONCURRENT path.

-- ---- evm_method_signatures: seed the most common selectors ------------------
-- Source: openchain.xyz signature dump filtered to the highest-traffic ones on
-- mainnet. We keep a tiny curated set on purpose; the API merges built-in Go
-- table + this DB table + verified-contract ABI in that order.
INSERT INTO evm_method_signatures (selector, signature) VALUES
  -- ERC-20
  (decode('a9059cbb','hex'), 'transfer(address,uint256)'),
  (decode('095ea7b3','hex'), 'approve(address,uint256)'),
  (decode('23b872dd','hex'), 'transferFrom(address,address,uint256)'),
  (decode('70a08231','hex'), 'balanceOf(address)'),
  (decode('18160ddd','hex'), 'totalSupply()'),
  (decode('06fdde03','hex'), 'name()'),
  (decode('95d89b41','hex'), 'symbol()'),
  (decode('313ce567','hex'), 'decimals()'),
  (decode('dd62ed3e','hex'), 'allowance(address,address)'),
  (decode('40c10f19','hex'), 'mint(address,uint256)'),
  (decode('42966c68','hex'), 'burn(uint256)'),
  (decode('79cc6790','hex'), 'burnFrom(address,uint256)'),
  (decode('d505accf','hex'), 'permit(address,address,uint256,uint256,uint8,bytes32,bytes32)'),
  -- ERC-721 / 1155
  (decode('42842e0e','hex'), 'safeTransferFrom(address,address,uint256)'),
  (decode('b88d4fde','hex'), 'safeTransferFrom(address,address,uint256,bytes)'),
  (decode('e985e9c5','hex'), 'isApprovedForAll(address,address)'),
  (decode('a22cb465','hex'), 'setApprovalForAll(address,bool)'),
  (decode('081812fc','hex'), 'getApproved(uint256)'),
  (decode('6352211e','hex'), 'ownerOf(uint256)'),
  (decode('c87b56dd','hex'), 'tokenURI(uint256)'),
  (decode('f242432a','hex'), 'safeTransferFrom(address,address,uint256,uint256,bytes)'),
  (decode('2eb2c2d6','hex'), 'safeBatchTransferFrom(address,address,uint256[],uint256[],bytes)'),
  -- WETH9
  (decode('d0e30db0','hex'), 'deposit()'),
  (decode('2e1a7d4d','hex'), 'withdraw(uint256)'),
  -- Uniswap V2 Router
  (decode('e8e33700','hex'), 'addLiquidity(address,address,uint256,uint256,uint256,uint256,address,uint256)'),
  (decode('f305d719','hex'), 'addLiquidityETH(address,uint256,uint256,uint256,address,uint256)'),
  (decode('baa2abde','hex'), 'removeLiquidity(address,address,uint256,uint256,uint256,address,uint256)'),
  (decode('02751cec','hex'), 'removeLiquidityETH(address,uint256,uint256,uint256,address,uint256)'),
  (decode('ded9382a','hex'), 'removeLiquidityETHWithPermit(address,uint256,uint256,uint256,address,uint256,bool,uint8,bytes32,bytes32)'),
  (decode('38ed1739','hex'), 'swapExactTokensForTokens(uint256,uint256,address[],address,uint256)'),
  (decode('8803dbee','hex'), 'swapTokensForExactTokens(uint256,uint256,address[],address,uint256)'),
  (decode('7ff36ab5','hex'), 'swapExactETHForTokens(uint256,address[],address,uint256)'),
  (decode('4a25d94a','hex'), 'swapTokensForExactETH(uint256,uint256,address[],address,uint256)'),
  (decode('18cbafe5','hex'), 'swapExactTokensForETH(uint256,uint256,address[],address,uint256)'),
  (decode('fb3bdb41','hex'), 'swapETHForExactTokens(uint256,address[],address,uint256)'),
  (decode('5c11d795','hex'), 'swapExactTokensForTokensSupportingFeeOnTransferTokens(uint256,uint256,address[],address,uint256)'),
  (decode('791ac947','hex'), 'swapExactTokensForETHSupportingFeeOnTransferTokens(uint256,uint256,address[],address,uint256)'),
  (decode('b6f9de95','hex'), 'swapExactETHForTokensSupportingFeeOnTransferTokens(uint256,address[],address,uint256)'),
  -- Uniswap V2 Pair
  (decode('6a627842','hex'), 'mint(address)'),
  (decode('89afcb44','hex'), 'burn(address)'),
  (decode('022c0d9f','hex'), 'swap(uint256,uint256,address,bytes)'),
  (decode('bc25cf77','hex'), 'skim(address)'),
  (decode('fff6cae9','hex'), 'sync()'),
  -- Multicall (cmd_aggregator pattern, used by routers/UIs)
  (decode('252dba42','hex'), 'aggregate((address,bytes)[])'),
  (decode('5ae401dc','hex'), 'multicall(uint256,bytes[])'),
  (decode('ac9650d8','hex'), 'multicall(bytes[])'),
  (decode('1f931c1c','hex'), 'diamondCut((address,uint8,bytes4[])[],address,bytes)'),
  -- Generic
  (decode('00000000','hex'), 'fallback()'),
  -- Proxies
  (decode('3659cfe6','hex'), 'upgradeTo(address)'),
  (decode('4f1ef286','hex'), 'upgradeToAndCall(address,bytes)'),
  -- Access control
  (decode('8da5cb5b','hex'), 'owner()'),
  (decode('f2fde38b','hex'), 'transferOwnership(address)'),
  (decode('715018a6','hex'), 'renounceOwnership()'),
  (decode('2f2ff15d','hex'), 'grantRole(bytes32,address)'),
  (decode('d547741f','hex'), 'revokeRole(bytes32,address)'),
  (decode('91d14854','hex'), 'hasRole(bytes32,address)')
ON CONFLICT (selector, signature) DO NOTHING;

-- ---- evm_event_signatures: seed common topic0s -----------------------------
INSERT INTO evm_event_signatures (topic0, signature) VALUES
  -- ERC-20
  (decode('ddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef','hex'), 'Transfer(address,address,uint256)'),
  (decode('8c5be1e5ebec7d5bd14f71427d1e84f3dd0314c0f7b2291e5b200ac8c7c3b925','hex'), 'Approval(address,address,uint256)'),
  -- ERC-721 (same Transfer topic, but one of the 3 indexed args is tokenId)
  (decode('17307eab39ab6107e8899845ad3d59bd9653f200f220920489ca2b5937696c31','hex'), 'ApprovalForAll(address,address,bool)'),
  -- ERC-1155
  (decode('c3d58168c5ae7397731d063d5bbf3d657854427343f4c083240f7aacaa2d0f62','hex'), 'TransferSingle(address,address,address,uint256,uint256)'),
  (decode('4a39dc06d4c0dbc64b70af90fd698a233a518aa5d07e595d983b8c0526c8f7fb','hex'), 'TransferBatch(address,address,address,uint256[],uint256[])'),
  -- Uniswap V2
  (decode('d78ad95fa46c994b6551d0da85fc275fe613ce37657fb8d5e3d130840159d822','hex'), 'Swap(address,uint256,uint256,uint256,uint256,address)'),
  (decode('1c411e9a96e071241c2f21f7726b17ae89e3cab4c78be50e062b03a9fffbbad1','hex'), 'Sync(uint112,uint112)'),
  (decode('4c209b5fc8ad50758f13e2e1088ba56a560dff690a1c6fef26394f4c03821c4f','hex'), 'Mint(address,uint256,uint256)'),
  (decode('dccd412f0b1252819cb1fd330b93224ca42612892bb3f4f789976e6d81936496','hex'), 'Burn(address,uint256,uint256,address)'),
  -- WETH
  (decode('e1fffcc4923d04b559f4d29a8bfc6cda04eb5b0d3c460751c2402c5c5cc9109c','hex'), 'Deposit(address,uint256)'),
  (decode('7fcf532c15f0a6db0bd6d0e038bea71d30d808c7d98cb3bf7268a95bf5081b65','hex'), 'Withdrawal(address,uint256)'),
  -- AccessControl
  (decode('2f8788117e7eff1d82e926ec794901d17c78024a50270940304540a733656f0d','hex'), 'RoleGranted(bytes32,address,address)'),
  (decode('f6391f5c32d9c69d2a47ea670b442974b53935d1edc7fd64eb21e047a839171b','hex'), 'RoleRevoked(bytes32,address,address)'),
  -- Ownership
  (decode('8be0079c531659141344cd1fd0a4f28419497f9722a3daafe3b4186f6b6457e0','hex'), 'OwnershipTransferred(address,address)')
ON CONFLICT (topic0, signature) DO NOTHING;
