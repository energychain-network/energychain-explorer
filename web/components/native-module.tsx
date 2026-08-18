'use client';

import Link from 'next/link';
import { useEffect, useState } from 'react';
import type { Col, NativeModule } from '@/lib/chain-modules';
import { nativeEntityHref } from '@/lib/chain-modules';
import { Badge, Card, Table } from '@/components/ui';
import { cn, fmtUnits, num, shortAddr, shortHash, timeAgo, SETTLEMENT_DECIMALS } from '@/lib/utils';

export function renderCell(col: Col, row: Record<string, any>): React.ReactNode {
  const v = row[col.key];
  if (v === null || v === undefined || v === '') {
    return <span className="text-ink-500">—</span>;
  }
  const s = String(v);
  switch (col.kind) {
    case 'addr':
      return (
        <Link href={`/address/${s}`} className="mono text-energy-400 hover:underline">
          {shortAddr(s)}
        </Link>
      );
    case 'tx':
      return (
        <Link href={`/tx/${s}`} className="mono text-energy-400 hover:underline">
          {shortHash(s)}
        </Link>
      );
    case 'height':
      return (
        <Link href={`/blocks/${s}`} className="num text-energy-400 hover:underline">
          #{num(v)}
        </Link>
      );
    case 'time':
      return <span className="text-xs text-ink-400">{timeAgo(s)}</span>;
    case 'amount': {
      if (col.dec) {
        const d = col.dec === 'entity' ? Number(row.decimals ?? 0) || 0 : SETTLEMENT_DECIMALS;
        return <span className="num">{fmtUnits(v as any, d)}</span>;
      }
      return <span className="num">{num(v)}</span>;
    }
    case 'bool':
      return v === true || s === 'true' ? (
        <Badge tone="success">yes</Badge>
      ) : (
        <Badge>no</Badge>
      );
    case 'badge':
      return <Badge>{s}</Badge>;
    case 'entity': {
      const href = col.entity ? nativeEntityHref(col.entity, s) : null;
      return href ? (
        <Link href={href} className="mono text-energy-400 hover:underline">
          {s.length > 24 ? shortAddr(s) : s}
        </Link>
      ) : (
        <span className="mono text-ink-200">{s}</span>
      );
    }
    default:
      return <span className="text-ink-200">{s.length > 48 ? `${s.slice(0, 48)}…` : s}</span>;
  }
}

export function NativeModulePage({ module }: { module: NativeModule }) {
  const [tab, setTab] = useState(module.tabs[0]?.id ?? '');
  const [rows, setRows] = useState<Record<string, any>[]>([]);
  const [loading, setLoading] = useState(true);
  const active = module.tabs.find((t) => t.id === tab) ?? module.tabs[0];

  useEffect(() => {
    let aborted = false;
    setLoading(true);
    fetch(`/api-proxy/${active.apiKey}?limit=150`, { headers: { Accept: 'application/json' } })
      .then((r) => r.json())
      .then((j) => {
        if (aborted) return;
        const data = j?.data ?? j;
        setRows(Array.isArray(data) ? data : []);
      })
      .catch(() => !aborted && setRows([]))
      .finally(() => !aborted && setLoading(false));
    return () => {
      aborted = true;
    };
  }, [active.apiKey]);

  return (
    <div className="space-y-6">
      <Card glow>
        <h1 className="text-xl font-semibold text-white">{module.title}</h1>
        <p className="mt-1 text-sm text-ink-400">{module.description}</p>
      </Card>

      <div className="flex flex-wrap gap-1">
        {module.tabs.map((t) => (
          <button
            key={t.id}
            onClick={() => setTab(t.id)}
            className={cn(
              'rounded-md px-3 py-1.5 text-[13px] transition-colors',
              t.id === active.id
                ? 'bg-white/[0.08] text-white'
                : 'text-ink-400 hover:bg-white/[0.04] hover:text-white',
            )}
          >
            {t.label}
          </button>
        ))}
      </div>

      <Table>
        <thead>
          <tr className="text-left text-[11px] uppercase tracking-wider text-ink-400">
            {active.columns.map((c) => (
              <th key={c.key} className="px-4 py-2">
                {c.label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((r, i) => (
            <tr key={r.id ?? r.address ?? r.nonce ?? i} className="row-hover border-t border-white/5">
              {active.columns.map((c) => (
                <td key={c.key} className="px-4 py-2.5 align-top">
                  {renderCell(c, r)}
                </td>
              ))}
            </tr>
          ))}
          {!loading && !rows.length && (
            <tr>
              <td colSpan={active.columns.length} className="px-4 py-6 text-center text-sm text-ink-400">
                No data indexed yet for this view.
              </td>
            </tr>
          )}
          {loading && (
            <tr>
              <td colSpan={active.columns.length} className="px-4 py-6 text-center text-sm text-ink-500">
                Loading…
              </td>
            </tr>
          )}
        </tbody>
      </Table>
    </div>
  );
}
