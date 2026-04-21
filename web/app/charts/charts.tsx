'use client';

/**
 * Tiny self-contained SVG charts. We deliberately avoid pulling chart.js /
 * recharts because they balloon the bundle, and our charts are a couple of
 * lines + one pie. ResizeObserver makes them responsive without imports.
 */
import { useEffect, useRef, useState } from 'react';

function useWidth<T extends HTMLElement>() {
  const ref = useRef<T | null>(null);
  const [w, setW] = useState(0);
  useEffect(() => {
    if (!ref.current) return;
    const ro = new ResizeObserver(([e]) => setW(e.contentRect.width));
    ro.observe(ref.current);
    return () => ro.disconnect();
  }, []);
  return [ref, w] as const;
}

export function TPSChart({ data }: { data: any[] }) {
  const [ref, w] = useWidth<HTMLDivElement>();
  const h = 220;
  const pad = { l: 40, r: 12, t: 12, b: 28 };
  const width = Math.max(320, w);
  const innerW = width - pad.l - pad.r;
  const innerH = h - pad.t - pad.b;
  const max = Math.max(...data.map((d) => d.tps), 1);
  const xs = data.length > 1 ? innerW / (data.length - 1) : innerW;
  const path = data
    .map((d, i) => `${i === 0 ? 'M' : 'L'} ${pad.l + i * xs} ${pad.t + innerH - (d.tps / max) * innerH}`)
    .join(' ');
  const area = `${path} L ${pad.l + (data.length - 1) * xs} ${pad.t + innerH} L ${pad.l} ${pad.t + innerH} Z`;
  return (
    <div ref={ref}>
      <svg width={width} height={h} className="block">
        <defs>
          <linearGradient id="tpsg" x1="0" x2="0" y1="0" y2="1">
            <stop offset="0%" stopColor="rgb(34 197 94)" stopOpacity="0.4" />
            <stop offset="100%" stopColor="rgb(34 197 94)" stopOpacity="0" />
          </linearGradient>
        </defs>
        {[0.25, 0.5, 0.75, 1].map((p) => (
          <line key={p} x1={pad.l} x2={width - pad.r} y1={pad.t + innerH * (1 - p)} y2={pad.t + innerH * (1 - p)} stroke="rgb(255 255 255 / 0.06)" />
        ))}
        <path d={area} fill="url(#tpsg)" />
        <path d={path} fill="none" stroke="rgb(34 197 94)" strokeWidth={1.5} />
        <text x={pad.l - 4} y={pad.t + 6} textAnchor="end" fontSize="10" fill="rgb(148 163 184)">{max.toFixed(2)}</text>
        <text x={pad.l - 4} y={pad.t + innerH + 2} textAnchor="end" fontSize="10" fill="rgb(148 163 184)">0</text>
        <text x={pad.l} y={h - 8} fontSize="10" fill="rgb(148 163 184)">{fmtTime(data[0]?.time)}</text>
        <text x={width - pad.r} y={h - 8} textAnchor="end" fontSize="10" fill="rgb(148 163 184)">{fmtTime(data.at(-1)?.time)}</text>
      </svg>
    </div>
  );
}

export function GasPriceChart({ data }: { data: any[] }) {
  const [ref, w] = useWidth<HTMLDivElement>();
  const h = 220;
  const pad = { l: 56, r: 12, t: 12, b: 28 };
  const width = Math.max(320, w);
  const innerW = width - pad.l - pad.r;
  const innerH = h - pad.t - pad.b;
  // gwei = wei / 1e9. Postgres often serialises numerics with a trailing
  // ".000…" (avg_wei is the avg of an integer column but typed numeric), so
  // BigInt() throws — strip the decimals first, then divide.
  const toGwei = (s: string | number | null | undefined) => {
    if (s === null || s === undefined) return 0;
    const str = String(s);
    const intPart = str.includes('.') ? str.slice(0, str.indexOf('.')) : str;
    if (!intPart || intPart === '-' || /[^-\d]/.test(intPart)) return 0;
    try { return Number(BigInt(intPart) / 1_000_000_000n); } catch { return 0; }
  };
  const series = data.map((d) => ({ time: d.time, avg: toGwei(d.avg_wei), max: toGwei(d.max_wei), min: toGwei(d.min_wei) }));
  const max = Math.max(...series.flatMap((s) => [s.max, s.avg]), 1);
  const xs = series.length > 1 ? innerW / (series.length - 1) : innerW;
  const path = (k: 'avg' | 'max' | 'min') =>
    series.map((d, i) => `${i === 0 ? 'M' : 'L'} ${pad.l + i * xs} ${pad.t + innerH - (d[k] / max) * innerH}`).join(' ');
  return (
    <div ref={ref}>
      <svg width={width} height={h} className="block">
        {[0.25, 0.5, 0.75, 1].map((p) => (
          <line key={p} x1={pad.l} x2={width - pad.r} y1={pad.t + innerH * (1 - p)} y2={pad.t + innerH * (1 - p)} stroke="rgb(255 255 255 / 0.06)" />
        ))}
        <path d={path('max')} fill="none" stroke="rgb(248 113 113)" strokeOpacity="0.5" strokeWidth={1} strokeDasharray="3 2" />
        <path d={path('min')} fill="none" stroke="rgb(96 165 250)" strokeOpacity="0.5" strokeWidth={1} strokeDasharray="3 2" />
        <path d={path('avg')} fill="none" stroke="rgb(250 204 21)" strokeWidth={1.5} />
        <text x={pad.l - 4} y={pad.t + 6} textAnchor="end" fontSize="10" fill="rgb(148 163 184)">{max.toFixed(0)} gwei</text>
        <text x={pad.l - 4} y={pad.t + innerH + 2} textAnchor="end" fontSize="10" fill="rgb(148 163 184)">0</text>
        <g fontSize="10" fill="rgb(148 163 184)">
          <text x={width - pad.r - 110} y={pad.t + 12}>● avg</text>
          <text x={width - pad.r - 70} y={pad.t + 12}>● max</text>
          <text x={width - pad.r - 30} y={pad.t + 12}>● min</text>
        </g>
      </svg>
    </div>
  );
}

export function ValidatorShareChart({ data }: { data: any[] }) {
  // voting_power is a giant integer string. Same trick — strip any decimal
  // tail Postgres might add. Divide by 1e6 to fit in JS Number safely.
  const toNum = (s: string | undefined): number => {
    if (!s) return 0;
    const intPart = String(s).split('.')[0];
    try { return Number(BigInt(intPart) / 1_000_000n); } catch { return 0; }
  };
  const total = data.reduce((s, d) => s + toNum(d.voting_power), 0) || 1;
  const colors = [
    '#22d3ee', '#34d399', '#fbbf24', '#f97316', '#f472b6',
    '#a78bfa', '#60a5fa', '#facc15', '#4ade80', '#fb7185',
  ];
  let acc = 0;
  const size = 220;
  const r = 95;
  const cx = size / 2;
  const cy = size / 2;
  const arcs = data.slice(0, 25).map((d, i) => {
    const v = toNum(d.voting_power);
    const startA = (acc / total) * Math.PI * 2;
    acc += v;
    const endA = (acc / total) * Math.PI * 2;
    // SVG arc can't draw a full 360° arc with a single A command (start == end)
    // — split into two halves so a single-validator share renders as a full disk.
    const isFull = endA - startA >= Math.PI * 2 - 1e-6;
    const large = endA - startA > Math.PI ? 1 : 0;
    const x1 = cx + r * Math.sin(startA);
    const y1 = cy - r * Math.cos(startA);
    const x2 = cx + r * Math.sin(endA);
    const y2 = cy - r * Math.cos(endA);
    const path = isFull
      ? `M ${cx - r} ${cy} A ${r} ${r} 0 1 1 ${cx + r} ${cy} A ${r} ${r} 0 1 1 ${cx - r} ${cy} Z`
      : `M ${cx} ${cy} L ${x1} ${y1} A ${r} ${r} 0 ${large} 1 ${x2} ${y2} Z`;
    return {
      d: path,
      pct: (v / total) * 100,
      label: d.moniker || `validator ${i + 1}`,
      color: colors[i % colors.length],
    };
  });
  return (
    <div className="flex flex-col items-center gap-4 sm:flex-row">
      <svg width={size} height={size} viewBox={`0 0 ${size} ${size}`}>
        {arcs.map((a, i) => <path key={i} d={a.d} fill={a.color} fillOpacity={0.85} stroke="rgb(15 23 42)" strokeWidth={1} />)}
      </svg>
      <div className="grid w-full max-w-md grid-cols-1 gap-1 text-xs">
        {arcs.map((a, i) => (
          <div key={i} className="flex items-center justify-between gap-2">
            <span className="flex items-center gap-2 truncate text-ink-200">
              <span className="inline-block h-2 w-2 rounded-sm" style={{ background: a.color }} />
              {a.label}
            </span>
            <span className="num text-ink-400">{a.pct.toFixed(2)}%</span>
          </div>
        ))}
      </div>
    </div>
  );
}

function fmtTime(s?: string) {
  if (!s) return '';
  const d = new Date(s);
  return `${pad(d.getHours())}:${pad(d.getMinutes())}`;
}
function pad(n: number) { return n < 10 ? `0${n}` : `${n}`; }
