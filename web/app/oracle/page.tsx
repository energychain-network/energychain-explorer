import { api } from '@/lib/api';
import { Card, Table, AddrChip } from '@/components/ui';
import { timeAgo } from '@/lib/utils';

export const revalidate = 5;
export const metadata = { title: 'Oracle' };

export default async function OraclePage() {
  const feeds = await api.oracleFeeds().catch(() => []);
  return (
    <div className="space-y-6">
      <Card>
        <h1 className="text-xl font-semibold text-white">x/oracle module</h1>
        <p className="mt-1 text-sm text-ink-400">
          Latest reported value for each registered feed. Historical timeseries available via the API.
        </p>
      </Card>

      <Table>
        <thead>
          <tr className="text-left text-[11px] uppercase tracking-wider text-ink-400">
            <th className="px-4 py-2">Feed</th>
            <th className="px-4 py-2">Value</th>
            <th className="px-4 py-2">Oracle</th>
            <th className="px-4 py-2 text-right">Updated</th>
          </tr>
        </thead>
        <tbody>
          {feeds.map((f: any) => (
            <tr key={f.feed_id} className="row-hover border-t border-white/5">
              <td className="px-4 py-3 text-white">{f.feed_id}</td>
              <td className="px-4 py-3 num text-energy-400">{f.value || '—'}</td>
              <td className="px-4 py-3"><AddrChip value={f.oracle} href={`/address/${f.oracle}`} /></td>
              <td className="px-4 py-3 text-right text-xs text-ink-400">{timeAgo(f.updated_at)}</td>
            </tr>
          ))}
          {!feeds.length && (
            <tr><td colSpan={4} className="px-4 py-6 text-center text-sm text-ink-400">No feeds</td></tr>
          )}
        </tbody>
      </Table>
    </div>
  );
}
