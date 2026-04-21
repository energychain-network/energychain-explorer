/**
 * Tiny UI kit. Hand-rolled (no shadcn dependency) so the bundle stays lean.
 * Components: Card, Stat, Badge, Hash, AddressLink, Skeleton, EmptyState.
 */
import Link from 'next/link';
import { ReactNode } from 'react';
import { cn, shortHash, shortAddr } from '@/lib/utils';
export { CopyButton } from './copy-button';

export function Card({
  className,
  children,
  glow,
}: {
  className?: string;
  children: ReactNode;
  glow?: boolean;
}) {
  return (
    <div className={cn('glass p-5', glow && 'shadow-glow', className)}>
      {children}
    </div>
  );
}

export function Stat({
  label,
  value,
  hint,
  accent,
  live,
}: {
  label: string;
  value: ReactNode;
  hint?: ReactNode;
  accent?: 'energy' | 'plasma' | 'warn' | 'danger';
  live?: boolean;
}) {
  const accentColor =
    accent === 'plasma'
      ? 'text-plasma-500'
      : accent === 'warn'
      ? 'text-warn'
      : accent === 'danger'
      ? 'text-danger'
      : 'text-energy-400';
  return (
    <div className={cn('glass p-5', live && 'live-bar')}>
      <div className="stat-label">{label}</div>
      <div className={cn('stat-value mt-2', accent && accentColor)}>
        {value}
      </div>
      {hint && <div className="mt-1 text-xs text-ink-400">{hint}</div>}
    </div>
  );
}

export function Badge({
  children,
  tone = 'default',
}: {
  children: ReactNode;
  tone?: 'default' | 'success' | 'warn' | 'danger';
}) {
  const cls =
    tone === 'success'
      ? 'pill-success'
      : tone === 'warn'
      ? 'pill-warn'
      : tone === 'danger'
      ? 'pill-danger'
      : 'pill';
  return <span className={cls}>{children}</span>;
}

export function HashChip({
  value,
  href,
  className,
  short = true,
}: {
  value?: string | null;
  href?: string;
  className?: string;
  short?: boolean;
}) {
  if (!value) return <span className="text-ink-400">—</span>;
  const display = short ? shortHash(value) : value;
  const inner = (
    <span
      className={cn(
        'mono text-ink-100 hover:text-energy-400 transition-colors',
        className,
      )}
      title={value}
    >
      {display}
    </span>
  );
  return href ? <Link href={href}>{inner}</Link> : inner;
}

export function AddrChip({
  value,
  href,
  short = true,
}: {
  value?: string | null;
  href?: string;
  short?: boolean;
}) {
  if (!value) return <span className="text-ink-400">—</span>;
  const display = short ? shortAddr(value) : value;
  const inner = (
    <span className="mono text-plasma-500 hover:text-energy-400 transition-colors" title={value}>
      {display}
    </span>
  );
  return href ? <Link href={href}>{inner}</Link> : inner;
}

export function Skeleton({ className }: { className?: string }) {
  return (
    <div
      className={cn(
        'animate-pulse rounded-md bg-white/5',
        className,
      )}
    />
  );
}

export function EmptyState({
  title,
  description,
}: {
  title: string;
  description?: string;
}) {
  return (
    <div className="glass flex flex-col items-center justify-center gap-2 py-14 text-center">
      <div className="text-base font-medium text-ink-200">{title}</div>
      {description && <div className="max-w-md text-sm text-ink-400">{description}</div>}
    </div>
  );
}

export function SectionTitle({
  title,
  href,
  hint,
}: {
  title: string;
  href?: string;
  hint?: string;
}) {
  return (
    <div className="mb-3 flex items-end justify-between">
      <div>
        <h2 className="text-lg font-semibold tracking-tight text-white">{title}</h2>
        {hint && <p className="text-xs text-ink-400">{hint}</p>}
      </div>
      {href && (
        <Link
          href={href}
          className="text-xs text-energy-400 hover:text-energy-500"
        >
          View all →
        </Link>
      )}
    </div>
  );
}

export function Table({ children }: { children: ReactNode }) {
  return (
    <div className="glass overflow-hidden">
      <table className="w-full text-sm">{children}</table>
    </div>
  );
}
