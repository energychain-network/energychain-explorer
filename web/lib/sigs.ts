/**
 * Curated 4-byte function selector → canonical signature dictionary.
 *
 * The map mirrors the seed loaded into the indexer's `evm_method_signatures`
 * table by `migrations/0006_ux_v2.up.sql`. Keeping a parallel copy on the
 * client lets us label transactions instantly (no API round-trip) and degrade
 * gracefully when the API hasn't shipped the `method_sig` field yet.
 *
 * The labelOf() helper also supplies a short, human-readable display name so
 * tables can show "Transfer" instead of "transfer(address,uint256)".
 */

const RAW: Record<string, { sig: string; label: string }> = {
  // ERC-20
  '0xa9059cbb': { sig: 'transfer(address,uint256)',                                   label: 'Transfer' },
  '0x095ea7b3': { sig: 'approve(address,uint256)',                                    label: 'Approve' },
  '0x23b872dd': { sig: 'transferFrom(address,address,uint256)',                       label: 'Transfer From' },
  '0x70a08231': { sig: 'balanceOf(address)',                                          label: 'Balance Of' },
  '0x18160ddd': { sig: 'totalSupply()',                                               label: 'Total Supply' },
  '0x06fdde03': { sig: 'name()',                                                      label: 'Name' },
  '0x95d89b41': { sig: 'symbol()',                                                    label: 'Symbol' },
  '0x313ce567': { sig: 'decimals()',                                                  label: 'Decimals' },
  '0xdd62ed3e': { sig: 'allowance(address,address)',                                  label: 'Allowance' },
  '0x40c10f19': { sig: 'mint(address,uint256)',                                       label: 'Mint' },
  '0x42966c68': { sig: 'burn(uint256)',                                               label: 'Burn' },
  '0x79cc6790': { sig: 'burnFrom(address,uint256)',                                   label: 'Burn From' },
  '0xd505accf': { sig: 'permit(address,address,uint256,uint256,uint8,bytes32,bytes32)', label: 'Permit' },

  // ERC-721 / 1155
  '0x42842e0e': { sig: 'safeTransferFrom(address,address,uint256)',                   label: 'Safe Transfer' },
  '0xb88d4fde': { sig: 'safeTransferFrom(address,address,uint256,bytes)',             label: 'Safe Transfer (bytes)' },
  '0xe985e9c5': { sig: 'isApprovedForAll(address,address)',                           label: 'Is Approved For All' },
  '0xa22cb465': { sig: 'setApprovalForAll(address,bool)',                             label: 'Set Approval For All' },
  '0x081812fc': { sig: 'getApproved(uint256)',                                        label: 'Get Approved' },
  '0x6352211e': { sig: 'ownerOf(uint256)',                                            label: 'Owner Of' },
  '0xc87b56dd': { sig: 'tokenURI(uint256)',                                           label: 'Token URI' },
  '0xf242432a': { sig: 'safeTransferFrom(address,address,uint256,uint256,bytes)',     label: 'ERC1155 Transfer' },
  '0x2eb2c2d6': { sig: 'safeBatchTransferFrom(address,address,uint256[],uint256[],bytes)', label: 'ERC1155 Batch' },

  // WETH9
  '0xd0e30db0': { sig: 'deposit()',                                                   label: 'Wrap (Deposit)' },
  '0x2e1a7d4d': { sig: 'withdraw(uint256)',                                           label: 'Unwrap (Withdraw)' },

  // Uniswap V2 Router
  '0xe8e33700': { sig: 'addLiquidity(address,address,uint256,uint256,uint256,uint256,address,uint256)', label: 'Add Liquidity' },
  '0xf305d719': { sig: 'addLiquidityETH(address,uint256,uint256,uint256,address,uint256)',              label: 'Add Liquidity (ETH)' },
  '0xbaa2abde': { sig: 'removeLiquidity(address,address,uint256,uint256,uint256,address,uint256)',      label: 'Remove Liquidity' },
  '0x02751cec': { sig: 'removeLiquidityETH(address,uint256,uint256,uint256,address,uint256)',           label: 'Remove Liquidity (ETH)' },
  '0xded9382a': { sig: 'removeLiquidityETHWithPermit(address,uint256,uint256,uint256,address,uint256,bool,uint8,bytes32,bytes32)', label: 'Remove Liquidity (Permit)' },
  '0x38ed1739': { sig: 'swapExactTokensForTokens(uint256,uint256,address[],address,uint256)',           label: 'Swap (Exact In)' },
  '0x8803dbee': { sig: 'swapTokensForExactTokens(uint256,uint256,address[],address,uint256)',           label: 'Swap (Exact Out)' },
  '0x7ff36ab5': { sig: 'swapExactETHForTokens(uint256,address[],address,uint256)',                      label: 'Swap (ETH In)' },
  '0x4a25d94a': { sig: 'swapTokensForExactETH(uint256,uint256,address[],address,uint256)',              label: 'Swap (ETH Out)' },
  '0x18cbafe5': { sig: 'swapExactTokensForETH(uint256,uint256,address[],address,uint256)',              label: 'Swap (To ETH)' },
  '0xfb3bdb41': { sig: 'swapETHForExactTokens(uint256,address[],address,uint256)',                      label: 'Swap (ETH Exact)' },
  '0x5c11d795': { sig: 'swapExactTokensForTokensSupportingFeeOnTransferTokens(uint256,uint256,address[],address,uint256)', label: 'Swap (FoT)' },
  '0x791ac947': { sig: 'swapExactTokensForETHSupportingFeeOnTransferTokens(uint256,uint256,address[],address,uint256)',    label: 'Swap → ETH (FoT)' },
  '0xb6f9de95': { sig: 'swapExactETHForTokensSupportingFeeOnTransferTokens(uint256,address[],address,uint256)',            label: 'Swap ETH → (FoT)' },

  // Uniswap V2 Pair
  '0x6a627842': { sig: 'mint(address)',                                               label: 'LP Mint' },
  '0x89afcb44': { sig: 'burn(address)',                                               label: 'LP Burn' },
  '0x022c0d9f': { sig: 'swap(uint256,uint256,address,bytes)',                         label: 'LP Swap' },
  '0xbc25cf77': { sig: 'skim(address)',                                               label: 'Skim' },
  '0xfff6cae9': { sig: 'sync()',                                                      label: 'Sync' },

  // Multicall
  '0x252dba42': { sig: 'aggregate((address,bytes)[])',                                label: 'Aggregate' },
  '0x5ae401dc': { sig: 'multicall(uint256,bytes[])',                                  label: 'Multicall' },
  '0xac9650d8': { sig: 'multicall(bytes[])',                                          label: 'Multicall' },

  // Proxies
  '0x3659cfe6': { sig: 'upgradeTo(address)',                                          label: 'Upgrade Proxy' },
  '0x4f1ef286': { sig: 'upgradeToAndCall(address,bytes)',                             label: 'Upgrade & Call' },

  // Access control
  '0x8da5cb5b': { sig: 'owner()',                                                     label: 'Owner' },
  '0xf2fde38b': { sig: 'transferOwnership(address)',                                  label: 'Transfer Ownership' },
  '0x715018a6': { sig: 'renounceOwnership()',                                         label: 'Renounce Ownership' },
  '0x2f2ff15d': { sig: 'grantRole(bytes32,address)',                                  label: 'Grant Role' },
  '0xd547741f': { sig: 'revokeRole(bytes32,address)',                                 label: 'Revoke Role' },
  '0x91d14854': { sig: 'hasRole(bytes32,address)',                                    label: 'Has Role' },
};

/** sigOf returns the canonical text signature for a 0x-prefixed selector. */
export function sigOf(selector: string | null | undefined): string | undefined {
  if (!selector) return undefined;
  const k = selector.toLowerCase();
  return RAW[k]?.sig;
}

/**
 * labelOf returns a short, human-readable label suitable for tables and lists.
 * Falls back to the raw selector ("0xabcdef12") when nothing matches; the
 * caller can decide whether to also surface that or hide entirely.
 */
export function labelOf(selector: string | null | undefined, sig?: string | null): string | undefined {
  if (!selector && !sig) return undefined;
  if (selector) {
    const k = selector.toLowerCase();
    if (RAW[k]?.label) return RAW[k].label;
  }
  // If the API returned a sig but no built-in label, derive a short label by
  // capitalising the function name fragment.
  const text = sig || sigOf(selector);
  if (text) {
    const name = text.split('(')[0];
    if (name) {
      return name.charAt(0).toUpperCase() + name.slice(1).replace(/([A-Z])/g, ' $1').trim();
    }
  }
  return selector ?? undefined;
}

/** Convenience: returns true when we have a known label (not just the raw selector). */
export function isKnownSelector(selector: string | null | undefined): boolean {
  if (!selector) return false;
  return RAW[selector.toLowerCase()] !== undefined;
}
