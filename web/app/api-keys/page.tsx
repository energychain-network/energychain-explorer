'use client';

import { useEffect, useState } from 'react';
import { Card, Badge, CopyButton, SectionTitle } from '@/components/ui';

/**
 * API Keys self-service. We store keys client-side in localStorage so the user
 * keeps them across visits, but the actual key registration is performed by
 * the operator (via env / config). This page lets developers:
 *   - Try a key against the API and see their tier
 *   - Save it for use in the SDK / manual curls
 *
 * For ops: keys are registered via API_KEYS env var (comma-separated) per the
 * server `config.APIKeys` setting. Authenticated calls send `X-API-Key`.
 */

type KeyEntry = { name: string; key: string; addedAt: number; tier?: string };

const LS_KEY = 'ec_api_keys_v1';

export default function ApiKeysPage() {
  const [keys, setKeys] = useState<KeyEntry[]>([]);
  const [name, setName] = useState('');
  const [key, setKey] = useState('');
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  useEffect(() => {
    try {
      const raw = localStorage.getItem(LS_KEY);
      if (raw) setKeys(JSON.parse(raw));
    } catch {/* ignore */}
  }, []);

  const persist = (next: KeyEntry[]) => {
    setKeys(next);
    try { localStorage.setItem(LS_KEY, JSON.stringify(next)); } catch {/* ignore */}
  };

  const test = async () => {
    if (!key) return;
    setBusy(true);
    setErr(null);
    try {
      const r = await fetch('/api-proxy/overview', { headers: { 'X-API-Key': key } });
      if (!r.ok) {
        setErr(`HTTP ${r.status} ${r.statusText}`);
        return;
      }
      // Not all servers expose tier. Best-effort header parse.
      const tier = r.headers.get('X-RateLimit-Tier') || 'authenticated';
      const next = [...keys.filter((k) => k.key !== key), { name: name || 'untitled', key, addedAt: Date.now(), tier }];
      persist(next);
      setName('');
      setKey('');
    } catch (e: any) {
      setErr(e.message || 'request failed');
    } finally {
      setBusy(false);
    }
  };

  const remove = (k: string) => persist(keys.filter((x) => x.key !== k));

  return (
    <div className="space-y-6">
      <Card glow>
        <h1 className="text-xl font-semibold tracking-tight text-white">API keys</h1>
        <p className="mt-1 text-sm text-ink-400">
          Submit your assigned API key below. Anonymous calls are limited to{' '}
          <span className="text-energy-400">~2 req/s/IP</span>; authenticated calls get{' '}
          <span className="text-energy-400">100 req/s</span>. Send the key as the{' '}
          <code className="text-ink-200">X-API-Key</code> header on every request.
        </p>
        <p className="mt-2 text-xs text-ink-500">
          Keys are stored in your browser's <code>localStorage</code>; we never see them.
          To request a new key, contact the chain operator.
        </p>
      </Card>

      <Card>
        <SectionTitle title="Try a key" />
        <div className="grid gap-3 md:grid-cols-2">
          <label className="block">
            <div className="text-xs text-ink-400">Friendly name</div>
            <input value={name} onChange={(e) => setName(e.target.value)} placeholder="my-laptop"
                   className="glass-soft mt-1 w-full rounded-lg bg-transparent px-3 py-2 text-sm" />
          </label>
          <label className="block">
            <div className="text-xs text-ink-400">API key</div>
            <input value={key} onChange={(e) => setKey(e.target.value)} placeholder="ec_xxxxxxxxxxxxxx"
                   className="glass-soft mt-1 w-full rounded-lg bg-transparent px-3 py-2 text-sm font-mono" />
          </label>
        </div>
        <button onClick={test} disabled={busy || !key} className="mt-4 rounded-lg bg-energy-400/15 px-4 py-2 text-sm text-energy-400 hover:bg-energy-400/25 disabled:opacity-50">
          {busy ? 'Testing…' : 'Validate & save'}
        </button>
        {err && <div className="mt-2 text-xs text-danger-400">{err}</div>}
      </Card>

      <div>
        <SectionTitle title={`Saved keys (${keys.length})`} />
        {keys.length === 0 ? (
          <Card><p className="text-sm text-ink-400">No keys saved.</p></Card>
        ) : (
          <Card className="p-0">
            <table className="w-full text-sm">
              <thead className="text-left text-[11px] uppercase tracking-wider text-ink-400">
                <tr className="border-b border-white/5">
                  <th className="px-4 py-3">Name</th>
                  <th className="px-4 py-3">Key</th>
                  <th className="px-4 py-3">Tier</th>
                  <th className="px-4 py-3">Added</th>
                  <th className="px-4 py-3"></th>
                </tr>
              </thead>
              <tbody>
                {keys.map((k) => (
                  <tr key={k.key} className="border-b border-white/5 last:border-0">
                    <td className="px-4 py-3 text-ink-200">{k.name}</td>
                    <td className="px-4 py-3">
                      <span className="mono text-xs text-ink-300">{mask(k.key)}</span>
                      <CopyButton text={k.key} />
                    </td>
                    <td className="px-4 py-3"><Badge tone="success">{k.tier || 'auth'}</Badge></td>
                    <td className="px-4 py-3 text-xs text-ink-400">{new Date(k.addedAt).toLocaleString()}</td>
                    <td className="px-4 py-3 text-right">
                      <button onClick={() => remove(k.key)} className="text-xs text-ink-400 hover:text-danger-400">remove</button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </Card>
        )}
      </div>

      <Card>
        <SectionTitle title="Quick reference" />
        <pre className="overflow-x-auto rounded bg-black/40 p-3 text-[11px] leading-relaxed text-ink-200">
{`curl -H "X-API-Key: $YOUR_KEY" https://<api>/api/v1/overview

# Or in JS using @energychain/explorer-sdk
import { ExplorerClient } from '@energychain/explorer-sdk';
const c = new ExplorerClient({ baseUrl: 'https://<api>', apiKey: process.env.EC_KEY });
const ov = await c.overview();`}
        </pre>
      </Card>
    </div>
  );
}

function mask(k: string) {
  if (k.length <= 12) return k;
  return `${k.slice(0, 6)}…${k.slice(-4)}`;
}
