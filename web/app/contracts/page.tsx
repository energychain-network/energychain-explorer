import Link from 'next/link';
import { api } from '@/lib/api';
import { Card, AddrChip, Badge, EmptyState, SectionTitle } from '@/components/ui';
import { fullDate, timeAgo } from '@/lib/utils';

export const revalidate = 30;

export default async function VerifiedContractsPage({
  searchParams,
}: {
  searchParams: { q?: string };
}) {
  const q = (searchParams?.q || '').trim();
  const list = await api.verifiedContracts(q || undefined, 100).catch(() => []);
  return (
    <div className="space-y-6">
      <Card glow>
        <h1 className="text-xl font-semibold tracking-tight text-white">Verified contracts</h1>
        <p className="mt-1 text-sm text-ink-400">
          Contracts where source code has been published and matches deployed bytecode.
          Use the search box on the home page or visit
          <Link href="/verify" className="ml-1 text-energy-400 hover:underline">/verify</Link>
          to publish a new one.
        </p>
        <form className="mt-4 flex gap-2">
          <input
            name="q"
            defaultValue={q}
            placeholder="filter by contract name"
            className="glass-soft w-full max-w-md rounded-lg bg-transparent px-4 py-2 text-sm text-ink-100 outline-none ring-0 focus:ring-1 focus:ring-energy-400/40"
          />
          <button className="glass-soft rounded-lg px-4 py-2 text-sm text-energy-400 hover:bg-energy-400/10">Search</button>
        </form>
      </Card>

      <div>
        <SectionTitle title={`Verified (${list.length})`} hint="newest first" />
        {list.length === 0 ? (
          <EmptyState title="No verified contracts yet" description="Submit your first contract source via /verify to see it listed here." />
        ) : (
          <Card className="p-0">
            <table className="w-full text-sm">
              <thead className="text-left text-[11px] uppercase tracking-wider text-ink-400">
                <tr className="border-b border-white/5">
                  <th className="px-4 py-3">Address</th>
                  <th className="px-4 py-3">Name</th>
                  <th className="px-4 py-3">Compiler</th>
                  <th className="px-4 py-3">Optimizer</th>
                  <th className="px-4 py-3">Verified via</th>
                  <th className="px-4 py-3 text-right">Verified at</th>
                </tr>
              </thead>
              <tbody>
                {list.map((c: any) => (
                  <tr key={c.address} className="border-b border-white/5 last:border-0">
                    <td className="px-4 py-3">
                      <Link href={`/contracts/${c.address}`} className="text-energy-400 hover:underline">
                        <AddrChip value={c.address} />
                      </Link>
                    </td>
                    <td className="px-4 py-3 text-ink-200">{c.name}</td>
                    <td className="px-4 py-3 text-xs text-ink-300">{c.compiler_version}</td>
                    <td className="px-4 py-3">
                      {c.optimizer_enabled ? (
                        <Badge tone="success">{c.optimizer_runs ? `${c.optimizer_runs} runs` : 'on'}</Badge>
                      ) : (
                        <span className="text-ink-400 text-xs">off</span>
                      )}
                    </td>
                    <td className="px-4 py-3 text-xs text-ink-300">{c.verified_via}</td>
                    <td className="px-4 py-3 text-right text-xs text-ink-400" title={fullDate(c.verified_at)}>{timeAgo(c.verified_at)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </Card>
        )}
      </div>
    </div>
  );
}
