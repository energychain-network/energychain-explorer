import { api } from '@/lib/api';
import { num, timeAgo } from '@/lib/utils';
import { Card, HashChip, AddrChip, Badge, Table } from '@/components/ui';

export const revalidate = 5;
export const metadata = { title: 'Energy module' };

export default async function EnergyPage({
  searchParams,
}: {
  searchParams: { category?: string; submitter?: string };
}) {
  const records = (await api
    .energyRecords({ category: searchParams.category, submitter: searchParams.submitter, limit: 100 })
    .catch(() => [])) ?? [];
  const batches = (await api.energyBatches(20).catch(() => [])) ?? [];

  return (
    <div className="space-y-6">
      <Card glow>
        <h1 className="text-xl font-semibold text-white">x/energy module</h1>
        <p className="mt-1 text-sm text-ink-400">
          Append-only ledger of measured energy data. Each record is content-addressed by its
          SHA-256 hash; batches commit a Merkle root over their members.
        </p>
        <div className="mt-4 flex flex-wrap gap-3">
          {['solar', 'wind', 'hydro', 'storage', 'grid'].map((cat) => (
            <a
              key={cat}
              href={`/energy?category=${cat}`}
              className="pill hover:border-energy/40 hover:text-energy-400"
            >
              {cat}
            </a>
          ))}
        </div>
      </Card>

      <div className="grid gap-6 lg:grid-cols-3">
        <div className="lg:col-span-2">
          <h2 className="mb-3 text-sm font-medium uppercase tracking-wider text-ink-400">Records</h2>
          <Table>
            <thead>
              <tr className="text-left text-[11px] uppercase tracking-wider text-ink-400">
                <th className="px-4 py-2">ID</th>
                <th className="px-4 py-2">Category</th>
                <th className="px-4 py-2">Hash</th>
                <th className="px-4 py-2">Submitter</th>
                <th className="px-4 py-2 text-right">Block</th>
                <th className="px-4 py-2 text-right">Time</th>
              </tr>
            </thead>
            <tbody>
              {records.map((r) => (
                <tr key={r.id} className="row-hover border-t border-white/5">
                  <td className="px-4 py-2.5 num text-energy-400">#{r.id}</td>
                  <td className="px-4 py-2.5"><Badge>{r.category}</Badge></td>
                  <td className="px-4 py-2.5"><HashChip value={r.data_hash} /></td>
                  <td className="px-4 py-2.5"><AddrChip value={r.submitter} href={`/address/${r.submitter}`} /></td>
                  <td className="px-4 py-2.5 text-right">
                    <a className="num text-energy-400 hover:underline" href={`/blocks/${r.height}`}>
                      #{num(r.height)}
                    </a>
                  </td>
                  <td className="px-4 py-2.5 text-right text-xs text-ink-400">{timeAgo(r.time)}</td>
                </tr>
              ))}
              {!records.length && (
                <tr><td colSpan={6} className="px-4 py-6 text-center text-sm text-ink-400">No records</td></tr>
              )}
            </tbody>
          </Table>
        </div>

        <div>
          <h2 className="mb-3 text-sm font-medium uppercase tracking-wider text-ink-400">Latest batches</h2>
          <Card>
            <ul className="space-y-3">
              {batches.map((b: any) => (
                <li key={b.id} className="glass-soft p-3">
                  <div className="flex items-center justify-between">
                    <span className="num text-energy-400">batch #{b.id}</span>
                    <span className="text-[11px] text-ink-400">{timeAgo(b.time)}</span>
                  </div>
                  <div className="mt-1 text-xs text-ink-300">
                    {b.size} records · root <HashChip value={b.merkle_root} />
                  </div>
                  <div className="mt-1 text-[11px] text-ink-400">
                    by <AddrChip value={b.submitter} href={`/address/${b.submitter}`} />
                  </div>
                </li>
              ))}
              {!batches.length && <li className="text-sm text-ink-400">No batches yet</li>}
            </ul>
          </Card>
        </div>
      </div>
    </div>
  );
}
