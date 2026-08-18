import { clsx, type ClassValue } from 'clsx';
import { twMerge } from 'tailwind-merge';
import { formatDistanceToNowStrict } from 'date-fns';

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}

export function shortHash(h?: string | null, head = 8, tail = 6) {
  if (!h) return '';
  const s = h.startsWith('0x') ? h : `0x${h}`;
  if (s.length <= head + tail + 3) return s;
  return `${s.slice(0, head)}…${s.slice(-tail)}`;
}

export function shortAddr(a?: string | null, head = 10, tail = 6) {
  if (!a) return '';
  if (a.length <= head + tail + 3) return a;
  return `${a.slice(0, head)}…${a.slice(-tail)}`;
}

/** Native chain denom (uecy) decimal places — baked at build from NEXT_PUBLIC_NATIVE_DECIMALS. */
export const NATIVE_DECIMALS = Number(process.env.NEXT_PUBLIC_NATIVE_DECIMALS || '18') || 18;
export const DISPLAY_DENOM = process.env.NEXT_PUBLIC_DISPLAY_DENOM || 'ECY';

/**
 * Decimal places of the settlement stablecoins (x/stableusd denoms such as
 * scnUSD/scnEUR). These back rwatoken redemption prices/pools, offering
 * subscription capital and mincast treasuries, all stored as base units.
 * Defaults to 6 (matching the chain's USD/EUR denoms); override per
 * deployment via NEXT_PUBLIC_SETTLEMENT_DECIMALS.
 */
export const SETTLEMENT_DECIMALS = Number(process.env.NEXT_PUBLIC_SETTLEMENT_DECIMALS || '6') || 6;

const fmt = new Intl.NumberFormat('en-US');
export function num(n?: number | string | bigint | null) {
  if (n === null || n === undefined) return '—';
  if (typeof n === 'bigint') return fmt.format(n);
  if (typeof n === 'string') return fmt.format(Number(n));
  return fmt.format(n);
}

export function timeAgo(t?: string | Date | null) {
  if (!t) return '';
  const d = typeof t === 'string' ? new Date(t) : t;
  return formatDistanceToNowStrict(d, { addSuffix: true });
}

export function decimals(amount: string | bigint, decimal = 18, max = 6) {
  try {
    const big = typeof amount === 'string' ? BigInt(amount) : amount;
    const div = 10n ** BigInt(decimal);
    const whole = big / div;
    const remainder = big % div;
    if (remainder === 0n) return whole.toString();
    let frac = remainder.toString().padStart(decimal, '0').slice(0, max);
    frac = frac.replace(/0+$/, '');
    return frac ? `${whole.toString()}.${frac}` : whole.toString();
  } catch {
    return String(amount);
  }
}

/**
 * fmtUnits scales a base-unit integer string by `dec` decimals and adds
 * thousands separators to the whole part — the human-readable form of an
 * on-chain amount. dec=0 returns a plain grouped integer.
 */
export function fmtUnits(amount: string | number | bigint | null | undefined, dec = 0, max = 6) {
  if (amount === null || amount === undefined || amount === '') return '0';
  const s = dec > 0 ? decimals(typeof amount === 'number' ? BigInt(Math.trunc(amount)) : (amount as any), dec, max) : String(amount);
  const dot = s.indexOf('.');
  if (dot === -1) return num(s);
  return `${num(s.slice(0, dot))}.${s.slice(dot + 1)}`;
}

export function gasPercent(used: number, limit: number) {
  if (!limit) return 0;
  return Math.min(100, Math.round((used / limit) * 100));
}

export function fullDate(t?: string | Date | null) {
  if (!t) return '';
  const d = typeof t === 'string' ? new Date(t) : t;
  if (Number.isNaN(d.getTime())) return '';
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(
    d.getHours(),
  )}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}

// gwei (10^9) display for EVM gas-price values stored in wei.
export function gwei(weiStr?: string | null, max = 4) {
  if (!weiStr) return '0';
  try {
    const wei = BigInt(weiStr);
    const giga = 10n ** 9n;
    const whole = wei / giga;
    const remainder = wei % giga;
    if (remainder === 0n) return whole.toString();
    let frac = remainder.toString().padStart(9, '0').slice(0, max);
    frac = frac.replace(/0+$/, '');
    return frac ? `${whole.toString()}.${frac}` : whole.toString();
  } catch {
    return weiStr;
  }
}

// txFee returns "gas_used × gas_price" rendered as ECY (18 decimals).
export function txFeeECY(gasUsed?: number | string | null, gasPriceWei?: string | null) {
  if (gasUsed == null || !gasPriceWei) return '0';
  try {
    return decimals(BigInt(gasUsed) * BigInt(gasPriceWei));
  } catch {
    return '0';
  }
}

/** uecy / native base units → human ECY (default 18 decimals). */
export function uecyToECY(amount: string | bigint, max = 6) {
  return decimals(amount, NATIVE_DECIMALS, max);
}

/** Format native staking / balance amounts (uecy) for display. */
export function formatECY(amount: string | bigint | null | undefined, max = 4) {
  if (amount == null || amount === '') return '0';
  const s = uecyToECY(amount, max);
  const dot = s.indexOf('.');
  if (dot === -1) return num(s);
  return `${num(s.slice(0, dot))}.${s.slice(dot + 1)}`;
}

/** Virtualized list height — fills large screens without clipping the page footer. */
export function virtualListHeight(offsetRem = 14) {
  return `max(420px, calc(100vh - ${offsetRem}rem))`;
}
