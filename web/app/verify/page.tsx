'use client';
import { useState } from 'react';
import { Card, Badge } from '@/components/ui';
import { api } from '@/lib/api';

const COMPILERS = ['0.8.20', '0.8.19', '0.8.17', '0.8.13', '0.7.6'];

export default function VerifyPage() {
  const [address, setAddress] = useState('');
  const [name, setName] = useState('');
  const [compiler, setCompiler] = useState(COMPILERS[0]);
  const [optimizer, setOptimizer] = useState(true);
  const [runs, setRuns] = useState(200);
  const [evm, setEvm] = useState('paris');
  const [source, setSource] = useState('');
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<any>(null);

  async function submit() {
    setBusy(true);
    setResult(null);
    try {
      const r = await api.verify({
        address,
        contract_name: name,
        compiler_version: compiler,
        optimizer_enabled: optimizer,
        optimizer_runs: runs,
        evm_version: evm,
        source: { 'Contract.sol': { content: source } },
      });
      setResult(r);
    } catch (e: any) {
      setResult({ error: String(e?.message || e) });
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-4">
      <Card glow>
        <h1 className="text-lg font-semibold text-white">Verify a contract</h1>
        <p className="mt-1 text-sm text-ink-400">
          Submit a Solidity source and we&apos;ll compile + bytecode-match against the
          deployed contract. Verified contracts get a <Badge tone="success">Verified</Badge> tag
          on their address page.
        </p>
      </Card>

      <Card>
        <div className="grid gap-4 md:grid-cols-2">
          <Field label="Contract address (0x..)">
            <input value={address} onChange={e => setAddress(e.target.value)}
              className="w-full rounded-lg border border-white/10 bg-white/[0.03] px-3 py-2 text-sm focus:border-energy/40 focus:outline-none" />
          </Field>
          <Field label="Contract name">
            <input value={name} onChange={e => setName(e.target.value)}
              className="w-full rounded-lg border border-white/10 bg-white/[0.03] px-3 py-2 text-sm focus:border-energy/40 focus:outline-none" />
          </Field>
          <Field label="Compiler version">
            <select value={compiler} onChange={e => setCompiler(e.target.value)}
              className="w-full rounded-lg border border-white/10 bg-white/[0.03] px-3 py-2 text-sm">
              {COMPILERS.map(c => <option key={c} value={c}>{c}</option>)}
            </select>
          </Field>
          <Field label="EVM version">
            <select value={evm} onChange={e => setEvm(e.target.value)}
              className="w-full rounded-lg border border-white/10 bg-white/[0.03] px-3 py-2 text-sm">
              {['paris','shanghai','london','berlin','istanbul'].map(v =>
                <option key={v} value={v}>{v}</option>)}
            </select>
          </Field>
          <Field label="Optimizer">
            <label className="flex items-center gap-2 text-sm text-ink-300">
              <input type="checkbox" checked={optimizer} onChange={e => setOptimizer(e.target.checked)} />
              enabled
            </label>
          </Field>
          <Field label="Runs">
            <input type="number" value={runs} onChange={e => setRuns(parseInt(e.target.value || '200'))}
              className="w-full rounded-lg border border-white/10 bg-white/[0.03] px-3 py-2 text-sm" />
          </Field>
        </div>

        <div className="mt-4">
          <Field label="Solidity source">
            <textarea value={source} onChange={e => setSource(e.target.value)} rows={16}
              placeholder="// SPDX-License-Identifier: MIT&#10;pragma solidity ^0.8.20;&#10;contract Foo { ... }"
              className="w-full rounded-lg border border-white/10 bg-white/[0.03] px-3 py-2 text-sm mono focus:border-energy/40 focus:outline-none" />
          </Field>
        </div>

        <div className="mt-4 flex justify-end">
          <button onClick={submit} disabled={busy || !address || !source}
            className="rounded-lg bg-energy px-4 py-2 text-sm font-medium text-ink-900 transition-opacity disabled:opacity-50">
            {busy ? 'Verifying…' : 'Submit'}
          </button>
        </div>
      </Card>

      {result && (
        <Card>
          <h2 className="text-sm font-medium uppercase tracking-wider text-ink-400">Result</h2>
          <pre className="mt-2 overflow-auto rounded bg-black/40 p-3 text-xs text-ink-200">
            {JSON.stringify(result, null, 2)}
          </pre>
        </Card>
      )}
    </div>
  );
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <label className="block">
      <div className="mb-1 text-[11px] uppercase tracking-wider text-ink-400">{label}</div>
      {children}
    </label>
  );
}
