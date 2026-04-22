import { notFound } from 'next/navigation';
import { api } from '@/lib/api';
import { Card, AddrChip, Badge, CopyButton, SectionTitle } from '@/components/ui';
import { ContractInteract } from '@/components/contract-interact';
import { fullDate } from '@/lib/utils';

export const revalidate = 60;

export default async function ContractSourcePage({ params }: { params: { address: string } }) {
  const c = await api.contractSource(params.address).catch(() => null);
  if (!c) notFound();

  const sources = extractSources(c.source);

  return (
    <div className="space-y-6">
      <Card glow>
        <div className="flex flex-wrap items-center gap-3">
          <Badge tone="success">verified</Badge>
          <h1 className="text-xl font-semibold text-white">{c.name}</h1>
          <span className="text-xs text-ink-400">{c.compiler_version}</span>
        </div>
        <div className="mt-2 flex items-center gap-1 text-sm text-ink-400">
          <AddrChip value={c.address} short={false} />
          <CopyButton text={c.address} />
        </div>
        <div className="mt-3 grid gap-2 text-xs md:grid-cols-3">
          <Field k="Optimizer" v={c.optimizer_enabled ? `on (${c.optimizer_runs ?? '—'} runs)` : 'off'} />
          <Field k="EVM version" v={c.evm_version || 'default'} />
          <Field k="License" v={c.license || 'unspecified'} />
          <Field k="Verified via" v={c.verified_via} />
          <Field k="Verified at" v={fullDate(c.verified_at)} />
        </div>
      </Card>

      <div>
        <SectionTitle title="Interact" hint="Read on-chain values, send transactions via your wallet, browse events" />
        <ContractInteract address={c.address} abi={c.abi} />
      </div>

      <div>
        <SectionTitle title="ABI" hint="JSON ABI parsed by the verifier" />
        <Card>
          <details>
            <summary className="cursor-pointer text-xs text-ink-300 hover:text-energy-400">Show ABI ({Array.isArray(c.abi) ? c.abi.length : 0} entries)</summary>
            <pre className="mt-3 overflow-x-auto rounded bg-black/40 p-3 text-[11px] leading-relaxed text-ink-200">
{JSON.stringify(c.abi, null, 2)}
            </pre>
          </details>
        </Card>
      </div>

      <div>
        <SectionTitle title={`Source files (${sources.length})`} />
        {sources.map((f) => (
          <details key={f.name} className="mb-3 glass" open={sources.length <= 1}>
            <summary className="cursor-pointer px-4 py-3 text-sm text-ink-200">{f.name}</summary>
            <pre className="overflow-x-auto bg-black/30 px-4 py-3 text-[11px] leading-relaxed text-ink-200">
{f.content}
            </pre>
          </details>
        ))}
      </div>
    </div>
  );
}

function Field({ k, v }: { k: string; v: React.ReactNode }) {
  return <div><span className="text-ink-400">{k}: </span><span className="text-ink-200">{v}</span></div>;
}

function extractSources(src: any): { name: string; content: string }[] {
  if (!src) return [];
  // Standard JSON input: { sources: { "Foo.sol": { content: "..." } } }
  if (typeof src === 'object' && src.sources && typeof src.sources === 'object') {
    return Object.entries(src.sources).map(([name, s]: [string, any]) => ({
      name,
      content: typeof s === 'string' ? s : (s?.content ?? ''),
    }));
  }
  // Single contract upload: { content: "..." }
  if (typeof src === 'object' && typeof src.content === 'string') {
    return [{ name: 'Source.sol', content: src.content }];
  }
  // Plain string fallback
  if (typeof src === 'string') return [{ name: 'Source.sol', content: src }];
  return [];
}
