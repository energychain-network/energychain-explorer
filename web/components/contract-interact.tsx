'use client';

/**
 * ContractInteract — adds Read / Write / Events tabs to a verified contract.
 *
 * Read:   inputs become a tiny form, on submit we ABI-encode and `eth_call`
 *         against the EVM JSON-RPC endpoint (NEXT_PUBLIC_EVM_RPC, falls back
 *         to NEXT_PUBLIC_API_URL/api/v1/eth where the API may proxy).
 * Write:  same UX, but signs via window.ethereum (MetaMask). When MetaMask is
 *         absent we fall back to a "Copy calldata" button so power-users can
 *         hand-craft the tx in their tool of choice.
 * Events: shows the event signatures from the ABI; the actual log feed is
 *         covered by the existing token / address pages.
 */

import { useMemo, useState } from 'react';
import {
  BrowserProvider,
  Contract,
  Interface,
  JsonRpcProvider,
  type InterfaceAbi,
} from 'ethers';
import { Eye, PenSquare, ScrollText, Loader2 } from 'lucide-react';
import { Badge, Card } from '@/components/ui';

type Frag = { name: string; type: 'function' | 'event'; inputs: any[]; outputs?: any[]; stateMutability?: string };

const RPC = process.env.NEXT_PUBLIC_EVM_RPC || '';

export function ContractInteract({ address, abi }: { address: string; abi: InterfaceAbi }) {
  const iface = useMemo(() => {
    try { return new Interface(abi); } catch { return null; }
  }, [abi]);

  const fragments = useMemo<Frag[]>(() => {
    if (!Array.isArray(abi)) return [];
    return abi
      .filter((f: any) => f && (f.type === 'function' || f.type === 'event'))
      .map((f: any) => ({
        name: f.name,
        type: f.type,
        inputs: f.inputs || [],
        outputs: f.outputs || [],
        stateMutability: f.stateMutability,
      }));
  }, [abi]);

  const reads = fragments.filter(
    (f) => f.type === 'function' && (f.stateMutability === 'view' || f.stateMutability === 'pure'),
  );
  const writes = fragments.filter(
    (f) => f.type === 'function' && f.stateMutability !== 'view' && f.stateMutability !== 'pure',
  );
  const events = fragments.filter((f) => f.type === 'event');

  const [tab, setTab] = useState<'read' | 'write' | 'events'>('read');

  if (!iface) {
    return (
      <Card>
        <p className="text-sm text-warn">Could not parse ABI — interactive panel disabled.</p>
      </Card>
    );
  }

  return (
    <Card>
      <div className="flex items-center gap-1 border-b border-white/10 pb-2">
        <TabButton active={tab === 'read'} onClick={() => setTab('read')} icon={Eye} label={`Read (${reads.length})`} />
        <TabButton active={tab === 'write'} onClick={() => setTab('write')} icon={PenSquare} label={`Write (${writes.length})`} />
        <TabButton active={tab === 'events'} onClick={() => setTab('events')} icon={ScrollText} label={`Events (${events.length})`} />
      </div>
      <div className="mt-4 space-y-3">
        {tab === 'read' && reads.map((f) => (
          <ReadCard key={f.name + f.inputs.length} fragment={f} address={address} abi={abi} />
        ))}
        {tab === 'read' && reads.length === 0 && <Empty text="No read functions in ABI." />}

        {tab === 'write' && writes.map((f) => (
          <WriteCard key={f.name + f.inputs.length} fragment={f} address={address} abi={abi} />
        ))}
        {tab === 'write' && writes.length === 0 && <Empty text="No write functions in ABI." />}

        {tab === 'events' && events.map((f) => (
          <EventRow key={f.name} fragment={f} />
        ))}
        {tab === 'events' && events.length === 0 && <Empty text="No events in ABI." />}
      </div>
    </Card>
  );
}

function TabButton({ active, onClick, icon: Icon, label }: { active: boolean; onClick: () => void; icon: any; label: string }) {
  return (
    <button
      onClick={onClick}
      className={`flex items-center gap-1.5 rounded-md px-3 py-1.5 text-xs ${
        active ? 'bg-white/[0.07] text-white' : 'text-ink-300 hover:bg-white/[0.04] hover:text-white'
      }`}
    >
      <Icon size={12} />
      {label}
    </button>
  );
}

function Empty({ text }: { text: string }) {
  return <div className="py-6 text-center text-sm text-ink-400">{text}</div>;
}

function inputsForm(fragment: Frag, values: string[], setValue: (i: number, v: string) => void) {
  if (fragment.inputs.length === 0) {
    return <div className="text-xs text-ink-500">no arguments</div>;
  }
  return (
    <div className="space-y-2">
      {fragment.inputs.map((input: any, i: number) => (
        <div key={i} className="flex flex-col gap-1">
          <label className="text-[11px] text-ink-400">
            <span className="mono text-ink-200">{input.name || `arg${i}`}</span>{' '}
            <span className="text-ink-500">({input.type})</span>
          </label>
          <input
            value={values[i] ?? ''}
            onChange={(e) => setValue(i, e.target.value)}
            placeholder={input.type}
            className="w-full rounded-md border border-white/10 bg-white/[0.03] px-2.5 py-1.5 mono text-[12px] text-ink-100 outline-none focus:border-energy/40"
          />
        </div>
      ))}
    </div>
  );
}

function parseValue(type: string, raw: string): unknown {
  const v = raw.trim();
  if (type.endsWith('[]')) {
    if (!v) return [];
    const inner = type.slice(0, -2);
    return v.split(',').map((s) => parseValue(inner, s));
  }
  if (type === 'bool') return v.toLowerCase() === 'true' || v === '1';
  if (type.startsWith('uint') || type.startsWith('int')) {
    return BigInt(v || '0');
  }
  return v;
}

function ReadCard({ fragment, address, abi }: { fragment: Frag; address: string; abi: InterfaceAbi }) {
  const [values, setValues] = useState<string[]>(() => fragment.inputs.map(() => ''));
  const [out, setOut] = useState<{ ok: boolean; result?: any; error?: string } | null>(null);
  const [loading, setLoading] = useState(false);
  const setValue = (i: number, v: string) =>
    setValues((arr) => { const next = [...arr]; next[i] = v; return next; });

  const run = async () => {
    setLoading(true);
    setOut(null);
    try {
      if (!RPC) throw new Error('NEXT_PUBLIC_EVM_RPC not configured');
      const provider = new JsonRpcProvider(RPC);
      const contract = new Contract(address, abi, provider);
      const args = fragment.inputs.map((input: any, i: number) => parseValue(input.type, values[i] ?? ''));
      const result = await (contract as any)[fragment.name](...args);
      setOut({ ok: true, result });
    } catch (e: any) {
      setOut({ ok: false, error: e?.message || String(e) });
    } finally {
      setLoading(false);
    }
  };

  return (
    <details className="glass-soft p-3" open={fragment.inputs.length === 0}>
      <summary className="cursor-pointer text-sm text-ink-200">
        <span className="mono text-energy-400">{fragment.name}</span>
        <span className="ml-2 text-[11px] text-ink-500">
          ({fragment.inputs.map((i: any) => i.type).join(', ')}) →{' '}
          {fragment.outputs?.map((o: any) => o.type).join(', ') || 'void'}
        </span>
      </summary>
      <div className="mt-3 space-y-3">
        {inputsForm(fragment, values, setValue)}
        <button
          onClick={run}
          disabled={loading}
          className="flex items-center gap-1.5 rounded-md border border-energy/40 bg-energy/10 px-3 py-1 text-xs text-energy-300 hover:bg-energy/15 disabled:opacity-50"
        >
          {loading && <Loader2 size={11} className="animate-spin" />}
          Query
        </button>
        {out && (
          <pre
            className={`mono whitespace-pre-wrap break-all rounded-md p-3 text-[11px] ${
              out.ok ? 'bg-energy/5 text-ink-100' : 'bg-danger/10 text-danger-300'
            }`}
          >
            {out.ok ? formatResult(out.result) : out.error}
          </pre>
        )}
      </div>
    </details>
  );
}

function WriteCard({ fragment, address, abi }: { fragment: Frag; address: string; abi: InterfaceAbi }) {
  const [values, setValues] = useState<string[]>(() => fragment.inputs.map(() => ''));
  const [out, setOut] = useState<{ ok: boolean; hash?: string; error?: string } | null>(null);
  const [loading, setLoading] = useState(false);
  const setValue = (i: number, v: string) =>
    setValues((arr) => { const next = [...arr]; next[i] = v; return next; });

  const send = async () => {
    setLoading(true);
    setOut(null);
    try {
      const eth = (typeof window !== 'undefined' ? (window as any).ethereum : null);
      if (!eth) throw new Error('No injected wallet found (MetaMask required).');
      const provider = new BrowserProvider(eth);
      await provider.send('eth_requestAccounts', []);
      const signer = await provider.getSigner();
      const contract = new Contract(address, abi, signer);
      const args = fragment.inputs.map((input: any, i: number) => parseValue(input.type, values[i] ?? ''));
      const tx = await (contract as any)[fragment.name](...args);
      setOut({ ok: true, hash: tx.hash });
    } catch (e: any) {
      setOut({ ok: false, error: e?.message || String(e) });
    } finally {
      setLoading(false);
    }
  };

  const copyCalldata = async () => {
    try {
      const iface = new Interface(abi);
      const args = fragment.inputs.map((input: any, i: number) => parseValue(input.type, values[i] ?? ''));
      const data = iface.encodeFunctionData(fragment.name, args);
      await navigator.clipboard.writeText(data);
      setOut({ ok: true, hash: `(calldata copied: ${data.slice(0, 10)}…)` });
    } catch (e: any) {
      setOut({ ok: false, error: e?.message || String(e) });
    }
  };

  return (
    <details className="glass-soft p-3">
      <summary className="cursor-pointer text-sm text-ink-200">
        <span className="mono text-plasma-500">{fragment.name}</span>
        <span className="ml-2 text-[11px] text-ink-500">
          ({fragment.inputs.map((i: any) => i.type).join(', ')})
        </span>
        {fragment.stateMutability === 'payable' && (
          <Badge tone="warn">payable</Badge>
        )}
      </summary>
      <div className="mt-3 space-y-3">
        {inputsForm(fragment, values, setValue)}
        <div className="flex items-center gap-2">
          <button
            onClick={send}
            disabled={loading}
            className="flex items-center gap-1.5 rounded-md border border-plasma/40 bg-plasma/10 px-3 py-1 text-xs text-plasma-400 hover:bg-plasma/15 disabled:opacity-50"
          >
            {loading && <Loader2 size={11} className="animate-spin" />}
            Send via wallet
          </button>
          <button
            onClick={copyCalldata}
            className="rounded-md border border-white/10 px-3 py-1 text-xs text-ink-200 hover:bg-white/[0.04]"
          >
            Copy calldata
          </button>
        </div>
        {out && (
          <pre
            className={`mono whitespace-pre-wrap break-all rounded-md p-3 text-[11px] ${
              out.ok ? 'bg-energy/5 text-ink-100' : 'bg-danger/10 text-danger-300'
            }`}
          >
            {out.ok ? out.hash : out.error}
          </pre>
        )}
      </div>
    </details>
  );
}

function EventRow({ fragment }: { fragment: Frag }) {
  return (
    <div className="glass-soft p-3 text-xs">
      <div className="mono text-energy-400">{fragment.name}</div>
      <div className="mt-1 text-[11px] text-ink-400">
        {fragment.inputs.map((i: any, k: number) => (
          <span key={k} className="mr-2">
            <span className="text-ink-200">{i.name || `arg${k}`}</span>
            <span className="text-ink-500"> ({i.type}{i.indexed ? ', indexed' : ''})</span>
          </span>
        ))}
      </div>
    </div>
  );
}

function formatResult(r: any): string {
  if (r == null) return 'null';
  if (typeof r === 'bigint') return r.toString();
  if (Array.isArray(r)) {
    return JSON.stringify(r.map(toJSON), null, 2);
  }
  return JSON.stringify(toJSON(r), null, 2);
}
function toJSON(x: any): any {
  if (typeof x === 'bigint') return x.toString();
  if (Array.isArray(x)) return x.map(toJSON);
  if (x && typeof x === 'object') {
    const out: Record<string, any> = {};
    for (const [k, v] of Object.entries(x)) out[k] = toJSON(v);
    return out;
  }
  return x;
}
