import Link from 'next/link';
import { redirect } from 'next/navigation';
import { api } from '@/lib/api';
import { Card, EmptyState, SectionTitle } from '@/components/ui';

export const dynamic = 'force-dynamic';

export default async function SearchPage({ searchParams }: { searchParams: { q?: string } }) {
  const q = (searchParams.q || '').trim();
  if (!q) {
    return (
      <Card>
        <h1 className="text-lg font-semibold text-white">Search</h1>
        <p className="mt-1 text-sm text-ink-400">Try a height, tx hash, address, validator name or token symbol.</p>
      </Card>
    );
  }

  // Try the strict typed router first; if it lands on a single result, jump.
  try {
    const r: any = await api.search(q);
    if (r.kind === 'block') redirect(`/blocks/${r.height}`);
    if (r.kind === 'tx') redirect(`/tx/${r.hash}`);
    if (r.kind === 'address') redirect(`/address/${r.addr}`);
    if (r.kind === 'validator') redirect(`/validators/${r.operator}`);
  } catch {}

  // Otherwise show the fuzzy panel.
  const fuzzy = await api.searchFuzzy(q).catch(() => []);
  return (
    <div className="space-y-6">
      <Card glow>
        <h1 className="text-lg font-semibold text-white">Results for &ldquo;{q}&rdquo;</h1>
        <p className="mt-1 text-sm text-ink-400">{fuzzy.length} match{fuzzy.length === 1 ? '' : 'es'}.</p>
      </Card>

      {fuzzy.length === 0 ? (
        <EmptyState
          title="No results"
          description="Try a partial hash (≥6 chars), a validator moniker, a token name, or a proposal title."
        />
      ) : (
        <div>
          <SectionTitle title="Fuzzy matches" hint="across blocks, txs, addresses, validators, tokens, contracts and proposals" />
          <Card className="p-0">
            <ul>
              {fuzzy.map((r: any, i: number) => (
                <li key={i} className="border-b border-white/5 last:border-0">
                  <Link href={r.href} className="flex items-center justify-between px-4 py-3 hover:bg-white/[0.04]">
                    <div className="min-w-0">
                      <div className="truncate text-sm text-ink-100">{r.label}</div>
                      {r.subtitle && <div className="mt-0.5 truncate text-xs text-ink-500">{r.subtitle}</div>}
                    </div>
                    <span className="ml-4 rounded-full bg-white/[0.05] px-2 py-0.5 text-[10px] uppercase text-energy-400">{r.kind}</span>
                  </Link>
                </li>
              ))}
            </ul>
          </Card>
        </div>
      )}
    </div>
  );
}
