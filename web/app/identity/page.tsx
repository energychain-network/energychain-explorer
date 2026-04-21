import { api } from '@/lib/api';
import { Card, Table, AddrChip, Badge } from '@/components/ui';
import { timeAgo } from '@/lib/utils';

export const revalidate = 10;
export const metadata = { title: 'Identity' };

export default async function IdentityPage({ searchParams }: { searchParams: { role?: string } }) {
  const list = await api.identity(searchParams.role).catch(() => []);
  return (
    <div className="space-y-6">
      <Card>
        <h1 className="text-xl font-semibold text-white">x/identity module</h1>
        <p className="mt-1 text-sm text-ink-400">
          On-chain registry of permissioned actors (VPP operators, auditors, oracles, …).
        </p>
        <div className="mt-3 flex gap-2">
          {['vpp', 'oracle', 'auditor'].map((r) => (
            <a key={r} href={`/identity?role=${r}`} className="pill hover:border-energy/40 hover:text-energy-400">{r}</a>
          ))}
        </div>
      </Card>

      <Table>
        <thead>
          <tr className="text-left text-[11px] uppercase tracking-wider text-ink-400">
            <th className="px-4 py-2">Address</th>
            <th className="px-4 py-2">Role</th>
            <th className="px-4 py-2">Status</th>
            <th className="px-4 py-2 text-right">Registered</th>
          </tr>
        </thead>
        <tbody>
          {list.map((r: any) => (
            <tr key={r.address} className="row-hover border-t border-white/5">
              <td className="px-4 py-3"><AddrChip value={r.address} href={`/address/${r.address}`} /></td>
              <td className="px-4 py-3"><Badge>{r.role}</Badge></td>
              <td className="px-4 py-3">
                <Badge tone={r.status === 'active' ? 'success' : r.status === 'revoked' ? 'danger' : 'warn'}>
                  {r.status}
                </Badge>
              </td>
              <td className="px-4 py-3 text-right text-xs text-ink-400">{timeAgo(r.registered_at)}</td>
            </tr>
          ))}
          {!list.length && (
            <tr><td colSpan={4} className="px-4 py-6 text-center text-sm text-ink-400">No identities</td></tr>
          )}
        </tbody>
      </Table>
    </div>
  );
}
