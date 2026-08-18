import Link from 'next/link';
import { api } from '@/lib/api';
import { Badge, Card, HashChip, Table } from '@/components/ui';
import { fmtUnits, num, shortAddr, timeAgo, SETTLEMENT_DECIMALS } from '@/lib/utils';

const ADDR_RE = /^(energy1[a-z0-9]{20,}|0x[a-fA-F0-9]{40})$/;

// Amount fields are stored as base-unit integers; to render human units we
// need their decimals. 'entity' uses the entity's own `decimals` field
// (e.g. an RWA token's units), 'settlement' uses the settlement stablecoin
// scale (redemption prices, treasuries, subscription capital). Fields not
// listed are shown as plain grouped integers (e.g. mincast `supply`, which
// is unit-less).
type DecSrc = 'entity' | 'settlement';

const AMOUNT_FIELDS: Record<string, Record<string, DecSrc>> = {
  rwatoken: { total_supply: 'entity', per_holder_cap: 'entity', redemption_price: 'settlement', pool_balance: 'settlement' },
  offering: {
    unit_price: 'settlement', soft_cap: 'settlement', hard_cap: 'settlement', raised: 'settlement',
    injected_total: 'settlement', required_injection: 'settlement', treasury: 'settlement',
    returns_pool: 'settlement', released_amount: 'settlement', default_treasury: 'settlement',
  },
  mincast: { treasury: 'settlement', floor_price: 'settlement', initial_price: 'settlement', reward_pool: 'settlement' },
  stableusd_denom: { supply: 'entity' },
};

const EXTRA_AMOUNT_FIELDS: Record<string, Record<string, DecSrc>> = {
  offering: { contributed: 'settlement', returns_claimed: 'settlement' },
};

function decFor(src: DecSrc, entityDecimals: number): number {
  return src === 'entity' ? entityDecimals : SETTLEMENT_DECIMALS;
}

function Value({ k, v }: { k: string; v: unknown }) {
  const s = String(v ?? '');
  if (!s) return <span className="text-ink-500">—</span>;
  if (ADDR_RE.test(s)) {
    return (
      <Link href={`/address/${s}`} className="mono text-energy-400 hover:underline">
        {shortAddr(s)}
      </Link>
    );
  }
  if (k === 'block_time' || k.endsWith('_at')) return <span>{timeAgo(s)}</span>;
  if (typeof v === 'boolean') return <Badge tone={v ? 'success' : 'default'}>{v ? 'yes' : 'no'}</Badge>;
  return <span className="break-all text-ink-200">{s}</span>;
}

/**
 * NativeEntityView renders a native-module entity: a key/value info card, an
 * optional secondary list (readings / clears / subscriptions), and the event
 * timeline. `kind` must be one of the API's entity kinds.
 */
export async function NativeEntityView({
  kind,
  id,
  title,
}: {
  kind: string;
  id: string;
  title: string;
}) {
  let data: any = null;
  try {
    data = await api.nativeEntity(kind, id);
  } catch {
    data = null;
  }

  if (!data) {
    return (
      <Card glow>
        <h1 className="text-lg font-semibold text-white">{title} {id}</h1>
        <p className="mt-2 text-sm text-ink-400">No indexed data found for this entity.</p>
      </Card>
    );
  }

  const info: Record<string, any> | undefined = data.info;
  const events: any[] = Array.isArray(data.events) ? data.events : [];
  const extraKey = ['readings', 'clears', 'subscriptions'].find((k) => Array.isArray(data[k]));
  const extra: any[] = extraKey ? data[extraKey] : [];

  // Decimals for human-unit amount formatting (see AMOUNT_FIELDS).
  const entityDecimals = Number(info?.decimals ?? 0) || 0;
  const amountMap = AMOUNT_FIELDS[kind] || {};
  const extraAmountMap = EXTRA_AMOUNT_FIELDS[kind] || {};

  return (
    <div className="space-y-6">
      <Card glow>
        <div className="mb-1 text-[11px] uppercase tracking-wider text-energy-400">{title}</div>
        <h1 className="mono break-all text-lg font-semibold text-white">{id}</h1>
        {info && (
          <dl className="mt-4 grid grid-cols-1 gap-x-8 gap-y-2 sm:grid-cols-2 lg:grid-cols-3">
            {Object.entries(info)
              .filter(([k]) => k !== 'block_time')
              .map(([k, v]) => (
                <div key={k} className="flex flex-col">
                  <dt className="text-[11px] uppercase tracking-wider text-ink-500">{k}</dt>
                  <dd className="text-sm">
                    {amountMap[k] ? (
                      <span className="num text-ink-200">{fmtUnits(v as any, decFor(amountMap[k], entityDecimals))}</span>
                    ) : (
                      <Value k={k} v={v} />
                    )}
                  </dd>
                </div>
              ))}
          </dl>
        )}
      </Card>

      {extraKey && (
        <div>
          <div className="mb-2 text-sm font-medium capitalize text-ink-200">{extraKey}</div>
          <Table>
            <thead>
              <tr className="text-left text-[11px] uppercase tracking-wider text-ink-400">
                {extra[0] &&
                  Object.keys(extra[0])
                    .filter((k) => k !== 'tx_hash')
                    .map((k) => (
                      <th key={k} className="px-4 py-2">
                        {k}
                      </th>
                    ))}
              </tr>
            </thead>
            <tbody>
              {extra.map((row, i) => (
                <tr key={i} className="row-hover border-t border-white/5">
                  {Object.entries(row)
                    .filter(([k]) => k !== 'tx_hash')
                    .map(([k, v]) => (
                      <td key={k} className="px-4 py-2.5 text-sm">
                        {k === 'block_time'
                          ? timeAgo(String(v))
                          : extraAmountMap[k]
                          ? <span className="num text-ink-200">{fmtUnits(v as any, decFor(extraAmountMap[k], entityDecimals))}</span>
                          : k.includes('value') || k === 'amount' || k === 'price' || k === 'qty'
                          ? num(v as any)
                          : <Value k={k} v={v} />}
                      </td>
                    ))}
                </tr>
              ))}
              {!extra.length && (
                <tr>
                  <td className="px-4 py-4 text-center text-sm text-ink-500">none</td>
                </tr>
              )}
            </tbody>
          </Table>
        </div>
      )}

      <div>
        <div className="mb-2 text-sm font-medium text-ink-200">Event Timeline</div>
        <Table>
          <thead>
            <tr className="text-left text-[11px] uppercase tracking-wider text-ink-400">
              <th className="px-4 py-2">Event</th>
              <th className="px-4 py-2">Action</th>
              <th className="px-4 py-2">Tx</th>
              <th className="px-4 py-2 text-right">Block</th>
              <th className="px-4 py-2 text-right">Time</th>
            </tr>
          </thead>
          <tbody>
            {events.map((e, i) => (
              <tr key={e.id ?? i} className="row-hover border-t border-white/5">
                <td className="px-4 py-2.5">
                  <Badge>{e.event_type}</Badge>
                </td>
                <td className="px-4 py-2.5 text-sm text-ink-300">{e.action || '—'}</td>
                <td className="px-4 py-2.5">
                  {e.tx_hash ? <HashChip value={e.tx_hash} href={`/tx/${e.tx_hash}`} /> : '—'}
                </td>
                <td className="px-4 py-2.5 text-right">
                  <Link href={`/blocks/${e.height}`} className="num text-energy-400 hover:underline">
                    #{num(e.height)}
                  </Link>
                </td>
                <td className="px-4 py-2.5 text-right text-xs text-ink-400">{timeAgo(e.block_time)}</td>
              </tr>
            ))}
            {!events.length && (
              <tr>
                <td colSpan={5} className="px-4 py-6 text-center text-sm text-ink-400">
                  No events.
                </td>
              </tr>
            )}
          </tbody>
        </Table>
      </div>
    </div>
  );
}
