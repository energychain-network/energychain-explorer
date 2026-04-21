import { api } from '@/lib/api';
import { Card, SectionTitle, EmptyState } from '@/components/ui';
import { TPSChart, GasPriceChart, ValidatorShareChart } from './charts';

export const revalidate = 30;

export default async function ChartsPage() {
  const [tps, gas, share] = await Promise.all([
    api.chartTPS().catch(() => []),
    api.chartGasPrice().catch(() => []),
    api.chartValidatorShare().catch(() => []),
  ]);
  return (
    <div className="space-y-6">
      <Card glow>
        <h1 className="text-xl font-semibold tracking-tight text-white">Network charts</h1>
        <p className="mt-1 text-sm text-ink-400">
          Live aggregates from the indexer's materialised views. Reaches back 6 hours.
        </p>
      </Card>

      <div>
        <SectionTitle title="Transactions per second" hint="last 6h, 1-min buckets" />
        {tps.length === 0 ? <EmptyState title="No TPS data yet" /> : (
          <Card><TPSChart data={tps} /></Card>
        )}
      </div>

      <div>
        <SectionTitle title="EVM gas price" hint="avg / min / max wei per minute" />
        {gas.length === 0 ? <EmptyState title="No EVM transactions in the window" /> : (
          <Card><GasPriceChart data={gas} /></Card>
        )}
      </div>

      <div>
        <SectionTitle title="Validator voting power share" hint="top 25 active" />
        {share.length === 0 ? <EmptyState title="No validators" /> : (
          <Card><ValidatorShareChart data={share} /></Card>
        )}
      </div>
    </div>
  );
}
