import { api } from '@/lib/api';
import { Card, Table, AddrChip, Badge } from '@/components/ui';
import { timeAgo } from '@/lib/utils';

export const revalidate = 10;
export const metadata = { title: 'Audit' };

export default async function AuditPage() {
  const list = await api.audit().catch(() => []);
  return (
    <div className="space-y-6">
      <Card>
        <h1 className="text-xl font-semibold text-white">x/audit module</h1>
        <p className="mt-1 text-sm text-ink-400">
          Tamper-evident event log of governance, identity, and policy changes.
        </p>
      </Card>

      <Table>
        <thead>
          <tr className="text-left text-[11px] uppercase tracking-wider text-ink-400">
            <th className="px-4 py-2">ID</th>
            <th className="px-4 py-2">Event</th>
            <th className="px-4 py-2">Actor</th>
            <th className="px-4 py-2 text-right">Block</th>
            <th className="px-4 py-2 text-right">Time</th>
          </tr>
        </thead>
        <tbody>
          {list.map((e: any) => (
            <tr key={e.id} className="row-hover border-t border-white/5">
              <td className="px-4 py-3 num text-energy-400">#{e.id}</td>
              <td className="px-4 py-3"><Badge>{e.event_type}</Badge></td>
              <td className="px-4 py-3"><AddrChip value={e.actor} href={`/address/${e.actor}`} /></td>
              <td className="px-4 py-3 text-right">
                <a className="num text-energy-400 hover:underline" href={`/blocks/${e.height}`}>#{e.height}</a>
              </td>
              <td className="px-4 py-3 text-right text-xs text-ink-400">{timeAgo(e.time)}</td>
            </tr>
          ))}
          {!list.length && (
            <tr><td colSpan={5} className="px-4 py-6 text-center text-sm text-ink-400">No audit events</td></tr>
          )}
        </tbody>
      </Table>
    </div>
  );
}
