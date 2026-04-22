/**
 * Cross-component ABI decoding helpers.
 *
 * Three call paths, in order of preference:
 *   1. Verified contract ABI (full type info, exact param names)
 *   2. Built-in canonical signature from sigs.ts (only parameter types, no names)
 *   3. Bare 4-byte selector (no decode, render hex)
 *
 * The helpers degrade gracefully: if ethers throws (mismatched length, etc.)
 * we fall back to the next layer rather than crashing the page.
 */

import { Interface, type InterfaceAbi } from 'ethers';
import { sigOf } from './sigs';

export type DecodedArg = {
  name: string;
  type: string;
  value: unknown;
};

export type DecodedFunction = {
  name: string;
  signature: string;
  selector: string;
  args: DecodedArg[];
  source: 'abi' | 'sigs';
};

export type DecodedLog = {
  name: string;
  signature: string;
  topic0: string;
  args: DecodedArg[];
  source: 'abi' | 'sigs';
};

/**
 * decodeWithABI parses a raw transaction input against a verified contract
 * ABI. Returns null when no matching function fragment is found or the
 * payload doesn't ABI-decode cleanly.
 */
export function decodeWithABI(abi: InterfaceAbi, input: string): DecodedFunction | null {
  if (!input || input === '0x' || input.length < 10) return null;
  try {
    const iface = new Interface(abi);
    const parsed = iface.parseTransaction({ data: input });
    if (!parsed) return null;
    return {
      name: parsed.name,
      signature: parsed.fragment.format('full'),
      selector: parsed.selector,
      args: parsed.fragment.inputs.map((p, i) => ({
        name: p.name || `arg${i}`,
        type: p.type,
        value: parsed.args[i],
      })),
      source: 'abi',
    };
  } catch {
    return null;
  }
}

/**
 * decodeWithSigs parses input against the built-in 4-byte selector dictionary
 * in sigs.ts. Useful when no verified ABI is available — we still get param
 * types (e.g. `address,uint256`) so the UI can render them as a labelled list.
 */
export function decodeWithSigs(input: string): DecodedFunction | null {
  if (!input || input === '0x' || input.length < 10) return null;
  const selector = input.slice(0, 10).toLowerCase();
  const sig = sigOf(selector);
  if (!sig) return null;
  try {
    const iface = new Interface([`function ${sig}`]);
    const parsed = iface.parseTransaction({ data: input });
    if (!parsed) return null;
    return {
      name: parsed.name,
      signature: parsed.fragment.format('full'),
      selector,
      args: parsed.fragment.inputs.map((p, i) => ({
        name: p.name || `arg${i}`,
        type: p.type,
        value: parsed.args[i],
      })),
      source: 'sigs',
    };
  } catch {
    return null;
  }
}

/**
 * decodeInput is the convenience entry point: try verified ABI first, fall
 * back to the built-in selector dictionary. Returns null only when neither
 * path succeeds.
 */
export function decodeInput(input: string, abi?: InterfaceAbi | null): DecodedFunction | null {
  if (abi) {
    const fromABI = decodeWithABI(abi, input);
    if (fromABI) return fromABI;
  }
  return decodeWithSigs(input);
}

/**
 * decodeLog accepts a topics + data pair (as returned from the API) and
 * decodes it against the supplied ABI. Topics[0] is the event keccak.
 */
export function decodeLogWithABI(abi: InterfaceAbi, topics: string[], data: string): DecodedLog | null {
  if (!topics?.length) return null;
  try {
    const iface = new Interface(abi);
    const parsed = iface.parseLog({ topics, data });
    if (!parsed) return null;
    return {
      name: parsed.name,
      signature: parsed.fragment.format('full'),
      topic0: topics[0],
      args: parsed.fragment.inputs.map((p, i) => ({
        name: p.name || `arg${i}`,
        type: p.type,
        value: parsed.args[i],
      })),
      source: 'abi',
    };
  } catch {
    return null;
  }
}

/** Common topic0s recognised without an ABI. Mirrors the indexer seed. */
const KNOWN_EVENTS: Record<string, string> = {
  '0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef':
    'event Transfer(address indexed from, address indexed to, uint256 value)',
  '0x8c5be1e5ebec7d5bd14f71427d1e84f3dd0314c0f7b2291e5b200ac8c7c3b925':
    'event Approval(address indexed owner, address indexed spender, uint256 value)',
  '0x17307eab39ab6107e8899845ad3d59bd9653f200f220920489ca2b5937696c31':
    'event ApprovalForAll(address indexed owner, address indexed operator, bool approved)',
  '0xc3d58168c5ae7397731d063d5bbf3d657854427343f4c083240f7aacaa2d0f62':
    'event TransferSingle(address indexed operator, address indexed from, address indexed to, uint256 id, uint256 value)',
  '0x4a39dc06d4c0dbc64b70af90fd698a233a518aa5d07e595d983b8c0526c8f7fb':
    'event TransferBatch(address indexed operator, address indexed from, address indexed to, uint256[] ids, uint256[] values)',
  '0xd78ad95fa46c994b6551d0da85fc275fe613ce37657fb8d5e3d130840159d822':
    'event Swap(address indexed sender, uint256 amount0In, uint256 amount1In, uint256 amount0Out, uint256 amount1Out, address indexed to)',
  '0x1c411e9a96e071241c2f21f7726b17ae89e3cab4c78be50e062b03a9fffbbad1':
    'event Sync(uint112 reserve0, uint112 reserve1)',
  '0x4c209b5fc8ad50758f13e2e1088ba56a560dff690a1c6fef26394f4c03821c4f':
    'event Mint(address indexed sender, uint256 amount0, uint256 amount1)',
  '0xdccd412f0b1252819cb1fd330b93224ca42612892bb3f4f789976e6d81936496':
    'event Burn(address indexed sender, uint256 amount0, uint256 amount1, address indexed to)',
  '0xe1fffcc4923d04b559f4d29a8bfc6cda04eb5b0d3c460751c2402c5c5cc9109c':
    'event Deposit(address indexed dst, uint256 wad)',
  '0x7fcf532c15f0a6db0bd6d0e038bea71d30d808c7d98cb3bf7268a95bf5081b65':
    'event Withdrawal(address indexed src, uint256 wad)',
  '0x8be0079c531659141344cd1fd0a4f28419497f9722a3daafe3b4186f6b6457e0':
    'event OwnershipTransferred(address indexed previousOwner, address indexed newOwner)',
};

/**
 * decodeLog: tries the supplied ABI first, then the built-in event signatures.
 * Returns null on any failure — the caller should render the raw topics+data
 * fallback in that case.
 */
export function decodeLog(topics: string[], data: string, abi?: InterfaceAbi | null): DecodedLog | null {
  if (abi) {
    const v = decodeLogWithABI(abi, topics, data);
    if (v) return v;
  }
  const t0 = topics[0]?.toLowerCase();
  if (!t0) return null;
  const sig = KNOWN_EVENTS[t0];
  if (!sig) return null;
  return decodeLogWithABI([sig], topics, data);
}

/**
 * formatArg makes a decoded ABI arg friendly for table cells. Big numbers
 * are stringified; addresses are lowercased; arrays render as comma-joined
 * compact lists. The caller is free to render `value` directly when it
 * needs richer behaviour (e.g. a clickable address link).
 */
export function formatArg(arg: DecodedArg, opts: { decimals?: number; max?: number } = {}): string {
  const { value, type } = arg;
  if (value == null) return '';
  const max = opts.max ?? 64;
  if (Array.isArray(value)) {
    const inner = (value as unknown[]).map((v) => String(v)).join(', ');
    return inner.length > max ? inner.slice(0, max - 1) + '…' : inner;
  }
  if (typeof value === 'bigint' || typeof value === 'number') {
    return value.toString();
  }
  if (type === 'address') {
    return String(value).toLowerCase();
  }
  const s = String(value);
  return s.length > max ? s.slice(0, max - 1) + '…' : s;
}
