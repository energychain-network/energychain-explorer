import { notFound } from 'next/navigation';
import { api } from '@/lib/api';
import {
  decimals,
  fullDate,
  gwei,
  timeAgo,
  txFeeECY,
  uecyToECY,
} from '@/lib/utils';
import { Card, HashChip, AddrChip, Badge, CopyButton } from '@/components/ui';
import { decodeInput, decodeLog, formatArg, type DecodedArg } from '@/lib/decode';
import { labelOf } from '@/lib/sigs';

export const revalidate = 30;

type Attr = Record<string, string>;
type Evt = { type: string; attributes: Attr };

const HIDDEN_EVENTS = new Set([
  'coin_spent',
  'coin_received',
  'transfer',
  'message',
  'tx',
]);

// Pull a single attribute out of a list of events, optionally restricted to a
// specific event type. Used to surface the fee_payer / acc_seq / signature that
// CometBFT emits as `tx` events.
function pickAttr(events: Evt[], evType: string, key: string): string | undefined {
  for (const e of events) {
    if (e.type !== evType) continue;
    const v = e.attributes?.[key];
    if (v) return v;
  }
  return undefined;
}

// Group events by msg_index when present, falling back to a single bucket so we
// still render miscellaneous block-level events.
function eventsByMsg(events: Evt[]): Map<number, Evt[]> {
  const out = new Map<number, Evt[]>();
  for (const e of events) {
    if (HIDDEN_EVENTS.has(e.type)) continue;
    const idxRaw = e.attributes?.msg_index;
    const idx = idxRaw === undefined ? -1 : parseInt(idxRaw, 10);
    if (!out.has(idx)) out.set(idx, []);
    out.get(idx)!.push(e);
  }
  return out;
}

function parseEvents(raw: unknown): Evt[] {
  if (!raw) return [];
  let arr: any = raw;
  if (typeof raw === 'string') {
    try {
      arr = JSON.parse(raw);
    } catch {
      return [];
    }
  }
  if (!Array.isArray(arr)) return [];
  return arr.filter((e: any) => e && typeof e === 'object' && e.type);
}

// Heuristic: known custom-module event keys that are pretty short and worth
// surfacing on the message card. Anything else falls into the raw attribute
// table further down the page.
const HEADLINE_KEYS = new Set([
  'category',
  'value',
  'submitter',
  'event_type',
  'target',
  'data',
  'metadata',
  'address',
  'role',
  'status',
  'id',
  'data_hash',
  'size',
  'amount',
  'denom',
  'recipient',
  'sender',
  'validator',
  'voter',
  'option',
  'proposal_id',
  'channel_id',
  'port_id',
  'sequence',
  'src_port',
  'src_channel',
  'dst_port',
  'dst_channel',
  'packet_data',
]);

function shortType(t: string) {
  // /energychain.oracle.v1.MsgSubmitData → MsgSubmitData
  const i = t.lastIndexOf('.');
  return i >= 0 ? t.slice(i + 1) : t;
}

export default async function TxDetail({ params }: { params: { hash: string } }) {
  const data = await api.txByHash(params.hash).catch(() => null);
  if (!data) notFound();
  const { kind, tx } = data;

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center gap-3">
        <Badge tone={kind === 'cosmos' ? 'success' : 'default'}>
          {kind} transaction
        </Badge>
        <h1 className="min-w-0 flex-1 truncate text-lg font-semibold text-white">
          <HashChip value={tx.hash} short={false} />
        </h1>
        <CopyButton text={tx.hash} />
      </div>

      <Card>
        <dl className="grid gap-x-8 gap-y-4 md:grid-cols-2">
          <F label="Status">
            <Badge
              tone={
                (kind === 'cosmos' ? tx.code === 0 : tx.status === 1)
                  ? 'success'
                  : 'danger'
              }
            >
              {kind === 'cosmos'
                ? tx.code === 0
                  ? 'success'
                  : `code ${tx.code}`
                : tx.status === 1
                ? 'success'
                : 'failed'}
            </Badge>
          </F>
          <F label="Block">
            <a
              className="num text-energy-400 hover:underline"
              href={`/blocks/${tx.height}`}
            >
              #{tx.height}
            </a>
            <span className="ml-2 text-xs text-ink-400">{timeAgo(tx.time)}</span>
          </F>
          <F label="Timestamp">
            <span className="text-ink-200">{fullDate(tx.time)}</span>
          </F>
          {kind === 'evm' ? <EvmHeader tx={tx} /> : <CosmosHeader tx={tx} />}
        </dl>
      </Card>

      {kind === 'cosmos' && tx.messages?.length > 0 && (
        <CosmosMessages tx={tx} />
      )}

      {kind === 'evm' && <EvmInputCard tx={tx} />}

      {kind === 'evm' && tx.token_transfers?.length > 0 && (
        <Card>
          <h2 className="mb-3 text-sm font-medium uppercase tracking-wider text-ink-400">
            Token transfers ({tx.token_transfers.length})
          </h2>
          <div className="space-y-2">
            {tx.token_transfers.map((tt: any, i: number) => (
              <div
                key={i}
                className="flex flex-wrap items-center gap-3 glass-soft p-3 text-xs"
              >
                <AddrChip value={tt.from} href={`/address/${tt.from}`} />
                <span className="text-ink-400">→</span>
                <AddrChip value={tt.to} href={`/address/${tt.to}`} />
                <span className="num text-energy-300">{tt.amount}</span>
                {tt.token_id && <Badge tone="default">#{tt.token_id}</Badge>}
                <span className="ml-auto text-ink-500">via</span>
                <AddrChip value={tt.contract} href={`/address/${tt.contract}`} />
              </div>
            ))}
          </div>
        </Card>
      )}

      {kind === 'evm' && tx.internal_txs?.length > 0 && (
        <Card>
          <h2 className="mb-3 text-sm font-medium uppercase tracking-wider text-ink-400">
            Internal transactions ({tx.internal_txs.length})
          </h2>
          <div className="space-y-2">
            {tx.internal_txs.map((it: any, i: number) => (
              <div
                key={i}
                className="flex flex-wrap items-center gap-3 glass-soft p-3 text-xs"
              >
                <Badge tone={it.error ? 'danger' : 'default'}>{it.type}</Badge>
                <AddrChip value={it.from} href={`/address/${it.from}`} />
                <span className="text-ink-400">→</span>
                {it.to ? (
                  <AddrChip value={it.to} href={`/address/${it.to}`} />
                ) : (
                  <span className="text-ink-500">create</span>
                )}
                {it.value && it.value !== '0' && (
                  <span className="num text-energy-300">{decimals(it.value)} ECY</span>
                )}
                {it.gas_used !== undefined && (
                  <span className="ml-auto num text-ink-400">
                    {it.gas_used.toLocaleString()} gas
                  </span>
                )}
                {it.error && <span className="text-danger-400">{it.error}</span>}
              </div>
            ))}
          </div>
        </Card>
      )}

      {kind === 'evm' && tx.logs?.length > 0 && <EvmLogsCard logs={tx.logs} />}

      {kind === 'cosmos' && <CosmosEventsCard events={parseEvents(tx.events)} />}

      {kind === 'cosmos' && tx.raw_log && tx.code !== 0 && (
        <Card>
          <h2 className="mb-3 text-sm font-medium uppercase tracking-wider text-ink-400">
            Raw log
          </h2>
          <pre className="mono whitespace-pre-wrap break-words rounded-md bg-ink-900/40 p-3 text-[11px] text-ink-300">
            {tx.raw_log}
          </pre>
        </Card>
      )}
    </div>
  );
}

function F({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div>
      <dt className="stat-label">{label}</dt>
      <dd className="mt-1 text-sm">{children}</dd>
    </div>
  );
}

function EvmHeader({ tx }: { tx: any }) {
  const fee = txFeeECY(tx.gas_used, tx.gas_price);
  return (
    <>
      <F label="From">
        <AddrChip value={tx.from} href={`/address/${tx.from}`} short={false} />
      </F>
      <F label="To">
        {tx.to ? (
          <AddrChip value={tx.to} href={`/address/${tx.to}`} short={false} />
        ) : tx.contract_address ? (
          <span>
            <Badge tone="success">contract created</Badge>{' '}
            <AddrChip
              value={tx.contract_address}
              href={`/address/${tx.contract_address}`}
              short={false}
            />
          </span>
        ) : (
          <span className="text-ink-400">contract creation</span>
        )}
      </F>
      <F label="Value">
        <span className="num text-energy-300">{decimals(tx.value || '0')} ECY</span>
      </F>
      <F label="Transaction fee">
        <span className="num text-energy-300">{fee} ECY</span>
        <span className="ml-2 text-xs text-ink-400">
          gas {tx.gas_used.toLocaleString()} × {gwei(tx.gas_price)} gwei
        </span>
      </F>
      <F label="Gas usage">
        <span className="num">{tx.gas_used.toLocaleString()}</span>
        <span className="text-ink-400"> / {tx.gas_limit.toLocaleString()}</span>
        <span className="ml-2 text-xs text-ink-500">
          ({Math.round((tx.gas_used / Math.max(1, tx.gas_limit)) * 100)}%)
        </span>
      </F>
      <F label="Gas price">
        <span className="num">{gwei(tx.gas_price)}</span>
        <span className="ml-1 text-xs text-ink-400">gwei</span>
      </F>
      <F label="Type">
        <Badge>type {tx.tx_type}</Badge>
        {tx.tx_type === 2 && (
          <span className="ml-2 text-xs text-ink-500">EIP-1559</span>
        )}
      </F>
      <F label="Nonce">
        <span className="num">{tx.nonce}</span>
      </F>
    </>
  );
}

function CosmosHeader({ tx }: { tx: any }) {
  const events = parseEvents(tx.events);
  const feePayer = pickAttr(events, 'tx', 'fee_payer');
  const accSeq = pickAttr(events, 'tx', 'acc_seq');
  const signature = pickAttr(events, 'tx', 'signature');
  const feeAttr = pickAttr(events, 'tx', 'fee'); // e.g. "3000000000000000uecy"

  // Parse `<amount><denom>` from fee event attribute when the bare numeric
  // fee_amount column is zero or empty.
  let feeText = '';
  if (tx.fee_amount && tx.fee_amount !== '0') {
    feeText = `${tx.fee_amount} ${tx.fee_denom || ''}`.trim();
  } else if (feeAttr) {
    const m = feeAttr.match(/^(\d+)([a-zA-Z][a-zA-Z0-9/]*)$/);
    if (m) {
      const denom = m[2];
      if (denom === 'uecy') {
        feeText = `${uecyToECY(m[1])} ECY`;
      } else {
        feeText = `${m[1]} ${denom}`;
      }
    } else {
      feeText = feeAttr;
    }
  } else {
    feeText = '0';
  }

  return (
    <>
      <F label="Signers">
        <div className="space-y-1">
          {(tx.signers || []).map((s: string) => (
            <div key={s}>
              <AddrChip value={s} href={`/address/${s}`} short={false} />
            </div>
          ))}
          {!tx.signers?.length && <span className="text-ink-400">—</span>}
        </div>
      </F>
      <F label="Fee">
        <span className="num text-energy-300">{feeText}</span>
        {feePayer && (
          <div className="mt-1 text-xs text-ink-400">
            payer: <AddrChip value={feePayer} href={`/address/${feePayer}`} />
          </div>
        )}
      </F>
      <F label="Gas">
        <span className="num">{tx.gas_used.toLocaleString()}</span>
        <span className="text-ink-400">
          {' '}
          / {tx.gas_wanted.toLocaleString()}
        </span>
        <span className="ml-2 text-xs text-ink-500">
          ({Math.round((tx.gas_used / Math.max(1, tx.gas_wanted)) * 100)}%)
        </span>
      </F>
      <F label="Memo">{tx.memo || <span className="text-ink-400">—</span>}</F>
      {accSeq && (
        <F label="Account / sequence">
          <span className="mono text-xs text-ink-200">{accSeq}</span>
        </F>
      )}
      {signature && (
        <F label="Signature">
          <span className="mono break-all text-[11px] text-ink-300">
            {signature}
          </span>
        </F>
      )}
    </>
  );
}

function CosmosMessages({ tx }: { tx: any }) {
  const allEvents = parseEvents(tx.events);
  const grouped = eventsByMsg(allEvents);
  return (
    <Card>
      <h2 className="mb-3 text-sm font-medium uppercase tracking-wider text-ink-400">
        Messages ({tx.messages.length})
      </h2>
      <div className="space-y-3">
        {tx.messages.map((m: any) => {
          const evs = grouped.get(m.index) ?? [];
          // Headline attributes — first non-empty match across all the events
          // attached to this message. Lets a single MsgSubmitData show
          // "category=… value=…" without unfolding the full attribute list.
          const headline: Array<[string, string]> = [];
          const seen = new Set<string>();
          for (const e of evs) {
            for (const [k, v] of Object.entries(e.attributes || {})) {
              if (!HEADLINE_KEYS.has(k)) continue;
              if (seen.has(k)) continue;
              if (v == null || v === '') continue;
              headline.push([k, String(v)]);
              seen.add(k);
              if (headline.length >= 6) break;
            }
            if (headline.length >= 6) break;
          }
          return (
            <div key={m.index} className="glass-soft p-4">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-2 text-sm">
                  <Badge tone="success">{shortType(m.type)}</Badge>
                  <span className="mono text-[11px] text-ink-500">{m.type}</span>
                </div>
                <div className="text-[11px] text-ink-400">#{m.index}</div>
              </div>
              {m.signer && (
                <div className="mt-2 text-xs text-ink-300">
                  Signer:{' '}
                  <AddrChip value={m.signer} href={`/address/${m.signer}`} />
                </div>
              )}
              {headline.length > 0 && (
                <dl className="mt-3 grid gap-x-6 gap-y-2 text-xs sm:grid-cols-2">
                  {headline.map(([k, v]) => (
                    <div key={k} className="min-w-0">
                      <dt className="text-ink-500">{k}</dt>
                      <dd className="mono mt-0.5 truncate text-ink-200" title={v}>
                        {v}
                      </dd>
                    </div>
                  ))}
                </dl>
              )}
              {evs.length > 0 && (
                <details className="mt-3">
                  <summary className="cursor-pointer text-[11px] uppercase tracking-wider text-ink-500 hover:text-ink-300">
                    {evs.length} event{evs.length > 1 ? 's' : ''}
                  </summary>
                  <div className="mt-2 space-y-2">
                    {evs.map((e, i) => (
                      <EventBlock key={i} ev={e} />
                    ))}
                  </div>
                </details>
              )}
            </div>
          );
        })}
      </div>
    </Card>
  );
}

function EventBlock({ ev }: { ev: Evt }) {
  const entries = Object.entries(ev.attributes || {});
  return (
    <div className="rounded-md bg-ink-900/40 p-3">
      <div className="mono text-[11px] text-energy-300">{ev.type}</div>
      {entries.length > 0 && (
        <table className="mt-1 w-full text-[11px]">
          <tbody>
            {entries.map(([k, v]) => (
              <tr key={k} className="align-top">
                <td className="w-32 py-0.5 pr-2 text-ink-500">{k}</td>
                <td className="mono py-0.5 text-ink-200 break-all">{String(v)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </div>
  );
}

function CosmosEventsCard({ events }: { events: Evt[] }) {
  const filtered = events.filter((e) => !HIDDEN_EVENTS.has(e.type));
  if (filtered.length === 0) return null;
  return (
    <Card>
      <details>
        <summary className="cursor-pointer text-sm font-medium uppercase tracking-wider text-ink-400 hover:text-ink-200">
          All events ({filtered.length})
        </summary>
        <div className="mt-3 space-y-2">
          {filtered.map((e, i) => (
            <EventBlock key={i} ev={e} />
          ))}
        </div>
      </details>
    </Card>
  );
}

/**
 * EvmLogsCard renders every log emitted by the transaction. We try to decode
 * each log against the built-in event-signature table from `lib/decode.ts`;
 * recognised events render as a friendly two-column key/value table while
 * unknown events fall back to the previous raw topic+data view.
 */
function EvmLogsCard({ logs }: { logs: any[] }) {
  return (
    <Card>
      <h2 className="mb-3 text-sm font-medium uppercase tracking-wider text-ink-400">
        Logs ({logs.length})
      </h2>
      <div className="space-y-3">
        {logs.map((l: any) => {
          const topics: string[] = l.topics || [];
          const decoded = decodeLog(topics, l.data || '0x');
          return (
            <div key={l.index} className="glass-soft p-4">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <AddrChip value={l.address} href={`/address/${l.address}`} short={false} />
                <div className="flex items-center gap-2 text-[11px] text-ink-400">
                  {decoded && (
                    <span title={decoded.signature}>
                      <Badge tone="success">{decoded.name}</Badge>
                    </span>
                  )}
                  <span>log #{l.index}</span>
                </div>
              </div>

              {decoded ? (
                <DecodedArgsTable args={decoded.args} />
              ) : (
                <div className="mt-2 space-y-1">
                  {topics.map((t, i) => (
                    <div
                      key={i}
                      className="flex flex-wrap items-baseline gap-2 text-[11px]"
                    >
                      <span className="w-16 shrink-0 text-ink-400">topic{i}</span>
                      <span className="mono break-all text-ink-200">{t}</span>
                    </div>
                  ))}
                  {l.data && l.data !== '0x' && (
                    <div className="flex flex-wrap items-baseline gap-2 text-[11px]">
                      <span className="w-16 shrink-0 text-ink-400">data</span>
                      <span className="mono break-all text-ink-200">{l.data}</span>
                    </div>
                  )}
                </div>
              )}

              {decoded && (topics.length > 0 || (l.data && l.data !== '0x')) && (
                <details className="mt-2">
                  <summary className="cursor-pointer text-[10px] uppercase tracking-wider text-ink-500 hover:text-ink-300">
                    raw topics + data
                  </summary>
                  <div className="mt-2 space-y-1">
                    {topics.map((t, i) => (
                      <div key={i} className="flex flex-wrap gap-2 text-[11px]">
                        <span className="w-16 shrink-0 text-ink-400">topic{i}</span>
                        <span className="mono break-all text-ink-300">{t}</span>
                      </div>
                    ))}
                    {l.data && l.data !== '0x' && (
                      <div className="flex flex-wrap gap-2 text-[11px]">
                        <span className="w-16 shrink-0 text-ink-400">data</span>
                        <span className="mono break-all text-ink-300">{l.data}</span>
                      </div>
                    )}
                  </div>
                </details>
              )}
            </div>
          );
        })}
      </div>
    </Card>
  );
}

/**
 * EvmInputCard prefers a decoded view of calldata when we recognise the 4-byte
 * selector (built-in dictionary today, contract ABI later when verification
 * lands). Falls back to the previous "selector + raw hex" layout otherwise.
 */
function EvmInputCard({ tx }: { tx: any }) {
  const input: string = tx.input || '0x';
  const isEmpty = !input || input === '0x';
  const bytes = isEmpty ? 0 : Math.max(0, (input.length - 2) / 2);
  const decoded = !isEmpty ? decodeInput(input) : null;
  const friendlyLabel = tx.method_id
    ? labelOf(tx.method_id, tx.method_sig)
    : null;

  return (
    <Card>
      <h2 className="mb-3 text-sm font-medium uppercase tracking-wider text-ink-400">
        Input data
      </h2>
      {isEmpty ? (
        <div className="text-sm text-ink-400">— (no calldata, plain transfer)</div>
      ) : (
        <>
          <div className="flex flex-wrap items-center gap-2 text-xs text-ink-400">
            <Badge>{bytes} bytes</Badge>
            {tx.method_id && (
              <>
                <span>method</span>
                <span className="mono text-ink-200">{tx.method_id}</span>
              </>
            )}
            {friendlyLabel && <Badge tone="success">{friendlyLabel}</Badge>}
            {decoded?.source === 'sigs' && (
              <span className="text-[11px] text-ink-500">decoded via 4byte dictionary</span>
            )}
            {decoded?.source === 'abi' && (
              <span className="text-[11px] text-energy-400">decoded via verified ABI</span>
            )}
          </div>

          {decoded ? (
            <>
              <div className="mt-2 mono text-[11px] text-ink-300">
                {decoded.signature}
              </div>
              <DecodedArgsTable args={decoded.args} />
            </>
          ) : (
            tx.method_sig && (
              <div className="mt-2 mono text-[11px] text-ink-400">
                signature: {tx.method_sig}
              </div>
            )
          )}

          <details className="mt-3">
            <summary className="cursor-pointer text-[11px] uppercase tracking-wider text-ink-500 hover:text-ink-300">
              show raw calldata
            </summary>
            <pre className="mono mt-2 max-h-72 overflow-auto whitespace-pre-wrap break-words rounded-md bg-ink-900/40 p-3 text-[11px] text-ink-300">
              {input}
            </pre>
          </details>
        </>
      )}
    </Card>
  );
}

/**
 * DecodedArgsTable renders the named arguments returned by the decoder. Address
 * args become clickable AddrChips; everything else is mono-formatted via the
 * shared `formatArg` helper. Designed to be reused by the input card and any
 * recognised event log.
 */
function DecodedArgsTable({ args }: { args: DecodedArg[] }) {
  if (!args.length) {
    return <div className="mt-2 text-[11px] text-ink-500">(no arguments)</div>;
  }
  return (
    <div className="mt-3 overflow-hidden rounded-md border border-white/5">
      <table className="w-full text-[12px]">
        <tbody>
          {args.map((a, i) => (
            <tr key={i} className="align-top border-t border-white/5 first:border-t-0">
              <td className="w-32 shrink-0 px-3 py-2 text-ink-400">
                <span className="mono text-ink-300">{a.name}</span>
                <span className="ml-1 text-[10px] text-ink-500">{a.type}</span>
              </td>
              <td className="px-3 py-2 text-ink-100">
                <DecodedValue arg={a} />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function DecodedValue({ arg }: { arg: DecodedArg }) {
  const { type, value } = arg;
  if (value == null) return <span className="text-ink-500">null</span>;
  if (type === 'address') {
    const addr = String(value).toLowerCase();
    return <AddrChip value={addr} href={`/address/${addr}`} short={false} />;
  }
  if (type === 'address[]' && Array.isArray(value)) {
    return (
      <div className="flex flex-wrap gap-1.5">
        {(value as unknown[]).map((v, i) => (
          <AddrChip
            key={i}
            value={String(v).toLowerCase()}
            href={`/address/${String(v).toLowerCase()}`}
          />
        ))}
      </div>
    );
  }
  if (type === 'bool') {
    return <Badge tone={value ? 'success' : 'default'}>{String(value)}</Badge>;
  }
  if (type.startsWith('bytes')) {
    return (
      <span className="mono break-all text-[11px] text-ink-200">{String(value)}</span>
    );
  }
  return (
    <span className="mono break-all text-ink-200">{formatArg(arg, { max: 200 })}</span>
  );
}
