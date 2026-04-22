'use client';

/**
 * Self-contained interactive SVG charts. Avoids chart.js / recharts to keep the
 * bundle tight; ResizeObserver makes them responsive. All line/area charts share
 * the same crosshair + tooltip behaviour via <LineChart>.
 *
 * Series API:
 *   <LineChart series={[{ key:'tps', label:'TPS', color:'#22c55e' }, ...]}
 *              data={rows}
 *              x="time"
 *              yFmt={v => v.toFixed(2)} />
 */

import { useEffect, useMemo, useRef, useState } from 'react';
import { useRouter } from 'next/navigation';

type Row = Record<string, any>;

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

export type Series = {
  key: string;
  label: string;
  color: string;
  area?: boolean;
  dashed?: boolean;
};

type LineChartProps = {
  series: Series[];
  data: Row[];
  x: string;
  yFmt?: (v: number) => string;
  unit?: string;
  height?: number;
};

/**
 * LineChart is the workhorse used by TPS / gas price / blocks-per-min /
 * active-addresses. Renders each series, draws a vertical crosshair on hover
 * and pops a tooltip with all series values for that x-bucket.
 */
export function LineChart({ series, data, x, yFmt = String, unit, height = 220 }: LineChartProps) {
  const [ref, w] = useWidth<HTMLDivElement>();
  const pad = { l: 56, r: 14, t: 16, b: 32 };
  const width = Math.max(320, w);
  const innerW = width - pad.l - pad.r;
  const innerH = height - pad.t - pad.b;

  const max = useMemo(
    () => Math.max(...data.flatMap((d) => series.map((s) => Number(d[s.key] ?? 0))), 1),
    [data, series],
  );
  const xs = data.length > 1 ? innerW / (data.length - 1) : innerW;

  const paths = series.map((s) => ({
    ...s,
    d: data
      .map((d, i) => {
        const v = Number(d[s.key] ?? 0);
        const yPx = pad.t + innerH - (v / max) * innerH;
        return `${i === 0 ? 'M' : 'L'} ${pad.l + i * xs} ${yPx}`;
      })
      .join(' '),
    area: s.area
      ? `M ${pad.l} ${pad.t + innerH} ` +
        data
          .map((d, i) => {
            const v = Number(d[s.key] ?? 0);
            return `L ${pad.l + i * xs} ${pad.t + innerH - (v / max) * innerH}`;
          })
          .join(' ') +
        ` L ${pad.l + (data.length - 1) * xs} ${pad.t + innerH} Z`
      : null,
  }));

  // Y-axis ticks at 25/50/75/100%.
  const ticks = [0, 0.25, 0.5, 0.75, 1];

  const [hover, setHover] = useState<{ i: number; x: number } | null>(null);
  const onMove = (e: React.MouseEvent<SVGSVGElement>) => {
    if (data.length === 0) return;
    const rect = (e.currentTarget as SVGElement).getBoundingClientRect();
    const xPos = e.clientX - rect.left - pad.l;
    if (xPos < 0 || xPos > innerW) {
      setHover(null);
      return;
    }
    const i = Math.min(data.length - 1, Math.max(0, Math.round(xPos / Math.max(xs, 1))));
    setHover({ i, x: pad.l + i * xs });
  };

  return (
    <div ref={ref} className="relative">
      <svg
        width={width}
        height={height}
        className="block"
        onMouseMove={onMove}
        onMouseLeave={() => setHover(null)}
      >
        <defs>
          {paths
            .filter((p) => p.area)
            .map((p) => (
              <linearGradient id={`area-${p.key}`} key={p.key} x1="0" x2="0" y1="0" y2="1">
                <stop offset="0%" stopColor={p.color} stopOpacity="0.35" />
                <stop offset="100%" stopColor={p.color} stopOpacity="0" />
              </linearGradient>
            ))}
        </defs>

        {ticks.map((t) => (
          <g key={t}>
            <line
              x1={pad.l}
              x2={width - pad.r}
              y1={pad.t + innerH * (1 - t)}
              y2={pad.t + innerH * (1 - t)}
              stroke="rgb(255 255 255 / 0.06)"
            />
            <text
              x={pad.l - 6}
              y={pad.t + innerH * (1 - t) + 3}
              textAnchor="end"
              fontSize="10"
              fill="rgb(148 163 184)"
            >
              {yFmt(max * t)}
            </text>
          </g>
        ))}
        {unit && (
          <text x={pad.l} y={pad.t - 4} fontSize="10" fill="rgb(148 163 184)">
            {unit}
          </text>
        )}

        {paths.map((p) => (
          <g key={p.key}>
            {p.area && <path d={p.area} fill={`url(#area-${p.key})`} />}
            <path
              d={p.d}
              fill="none"
              stroke={p.color}
              strokeWidth={1.6}
              strokeDasharray={p.dashed ? '3 3' : undefined}
            />
          </g>
        ))}

        {/* X-axis tick labels: first / mid / last */}
        {data.length > 0 && (
          <g fontSize="10" fill="rgb(148 163 184)">
            <text x={pad.l} y={height - 12}>
              {fmtTime(data[0]?.[x])}
            </text>
            {data.length > 2 && (
              <text x={pad.l + innerW / 2} y={height - 12} textAnchor="middle">
                {fmtTime(data[Math.floor(data.length / 2)]?.[x])}
              </text>
            )}
            <text x={width - pad.r} y={height - 12} textAnchor="end">
              {fmtTime(data.at(-1)?.[x])}
            </text>
          </g>
        )}

        {/* Series legend pills */}
        {series.length > 1 && (
          <g fontSize="10" fill="rgb(226 232 240)">
            {series.map((s, i) => (
              <g key={s.key} transform={`translate(${width - pad.r - 14 - i * 90}, ${pad.t + 8})`}>
                <circle cx="-4" cy="-3" r="3" fill={s.color} />
                <text x="2" y="0" textAnchor="end">
                  {s.label}
                </text>
              </g>
            ))}
          </g>
        )}

        {/* Crosshair + highlighted point */}
        {hover && (
          <g pointerEvents="none">
            <line
              x1={hover.x}
              x2={hover.x}
              y1={pad.t}
              y2={pad.t + innerH}
              stroke="rgb(148 163 184)"
              strokeOpacity="0.55"
              strokeDasharray="2 3"
            />
            {paths.map((p) => {
              const v = Number(data[hover.i]?.[p.key] ?? 0);
              const cy = pad.t + innerH - (v / max) * innerH;
              return <circle key={p.key} cx={hover.x} cy={cy} r="3.5" fill={p.color} />;
            })}
          </g>
        )}
      </svg>

      {/* HTML tooltip overlay (cleaner than SVG <text> for multi-line content) */}
      {hover && data[hover.i] && (
        <div
          className="pointer-events-none absolute z-20 rounded-md border border-white/10 bg-black/85 px-2.5 py-1.5 text-[11px] text-ink-100 shadow-lg backdrop-blur"
          style={{
            left: Math.min(hover.x + 10, width - 160),
            top: 8,
          }}
        >
          <div className="text-ink-400">{fmtTimeFull(data[hover.i][x])}</div>
          {series.map((s) => {
            const v = Number(data[hover.i][s.key] ?? 0);
            return (
              <div key={s.key} className="flex items-center gap-2">
                <span className="inline-block h-2 w-2 rounded-sm" style={{ background: s.color }} />
                <span className="text-ink-300">{s.label}</span>
                <span className="num ml-auto text-white">{yFmt(v)}</span>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}

// ---------- Specialised charts ----------------------------------------------

export function TPSChart({ data }: { data: any[] }) {
  return (
    <LineChart
      data={data}
      x="time"
      yFmt={(v) => v.toFixed(1)}
      unit="tx / sec"
      series={[{ key: 'tps', label: 'TPS', color: '#22c55e', area: true }]}
    />
  );
}

export function GasPriceChart({ data }: { data: any[] }) {
  // Postgres serialises numerics with trailing ".000…", so strip then BigInt.
  const toGwei = (s: any) => {
    if (s == null) return 0;
    const intPart = String(s).split('.')[0];
    if (!intPart || intPart === '-' || /[^-\d]/.test(intPart)) return 0;
    try {
      return Number(BigInt(intPart) / 1_000_000_000n);
    } catch {
      return 0;
    }
  };
  const series = data.map((d) => ({
    time: d.time,
    avg: toGwei(d.avg_wei),
    max: toGwei(d.max_wei),
    min: toGwei(d.min_wei),
  }));
  return (
    <LineChart
      data={series}
      x="time"
      yFmt={(v) => `${v.toFixed(0)}`}
      unit="gwei"
      series={[
        { key: 'max', label: 'max', color: '#f87171', dashed: true },
        { key: 'avg', label: 'avg', color: '#facc15' },
        { key: 'min', label: 'min', color: '#60a5fa', dashed: true },
      ]}
    />
  );
}

export function BlocksPerMinChart({ data }: { data: any[] }) {
  return (
    <LineChart
      data={data}
      x="time"
      yFmt={(v) => v.toFixed(0)}
      unit="blocks / bucket"
      series={[
        { key: 'blocks', label: 'blocks', color: '#22d3ee', area: true },
        { key: 'txs', label: 'txs', color: '#a78bfa' },
      ]}
    />
  );
}

export function GasPerBlockChart({ data }: { data: any[] }) {
  // values are bigints from the API; safe to render directly.
  return (
    <LineChart
      data={data}
      x="time"
      yFmt={(v) => fmtCompact(v)}
      unit="gas / block"
      series={[
        { key: 'p95_gas', label: 'p95', color: '#f97316', dashed: true },
        { key: 'avg_gas', label: 'avg', color: '#facc15' },
        { key: 'max_gas', label: 'max', color: '#f43f5e', dashed: true },
      ]}
    />
  );
}

export function ActiveAddressesChart({ data }: { data: any[] }) {
  return (
    <LineChart
      data={data}
      x="time"
      yFmt={(v) => v.toFixed(0)}
      unit="distinct senders"
      series={[{ key: 'active_addresses', label: 'active', color: '#34d399', area: true }]}
    />
  );
}

export function ValidatorShareChart({ data }: { data: any[] }) {
  const router = useRouter();
  const toNum = (s: string | undefined): number => {
    if (!s) return 0;
    const intPart = String(s).split('.')[0];
    try {
      return Number(BigInt(intPart) / 1_000_000n);
    } catch {
      return 0;
    }
  };
  const total = data.reduce((s, d) => s + toNum(d.voting_power), 0) || 1;
  const colors = [
    '#22d3ee', '#34d399', '#fbbf24', '#f97316', '#f472b6',
    '#a78bfa', '#60a5fa', '#facc15', '#4ade80', '#fb7185',
  ];
  let acc = 0;
  const size = 240;
  const r = 100;
  const cx = size / 2;
  const cy = size / 2;
  const arcs = data.slice(0, 25).map((d, i) => {
    const v = toNum(d.voting_power);
    const startA = (acc / total) * Math.PI * 2;
    acc += v;
    const endA = (acc / total) * Math.PI * 2;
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
      operator: d.operator_addr as string | undefined,
      color: colors[i % colors.length],
    };
  });
  return (
    <div className="flex flex-col items-center gap-4 sm:flex-row">
      <svg width={size} height={size} viewBox={`0 0 ${size} ${size}`}>
        {arcs.map((a, i) => (
          <path
            key={i}
            d={a.d}
            fill={a.color}
            fillOpacity={0.85}
            stroke="rgb(15 23 42)"
            strokeWidth={1}
            className={a.operator ? 'cursor-pointer transition hover:fill-opacity-100' : ''}
            onClick={() => a.operator && router.push(`/validators/${a.operator}`)}
          >
            <title>{`${a.label} — ${a.pct.toFixed(2)}%`}</title>
          </path>
        ))}
      </svg>
      <div className="grid w-full max-w-md grid-cols-1 gap-1 text-xs">
        {arcs.map((a, i) => (
          <button
            key={i}
            type="button"
            disabled={!a.operator}
            onClick={() => a.operator && router.push(`/validators/${a.operator}`)}
            className={`flex items-center justify-between gap-2 rounded px-1.5 py-0.5 text-left ${
              a.operator ? 'hover:bg-white/5' : 'cursor-default'
            }`}
          >
            <span className="flex items-center gap-2 truncate text-ink-200">
              <span className="inline-block h-2 w-2 rounded-sm" style={{ background: a.color }} />
              {a.label}
            </span>
            <span className="num text-ink-400">{a.pct.toFixed(2)}%</span>
          </button>
        ))}
      </div>
    </div>
  );
}

// ---------- helpers ----------------------------------------------------------

function fmtTime(s?: string) {
  if (!s) return '';
  const d = new Date(s);
  return `${pad(d.getHours())}:${pad(d.getMinutes())}`;
}
function fmtTimeFull(s?: string) {
  if (!s) return '';
  const d = new Date(s);
  return `${d.toLocaleDateString()} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}
function pad(n: number) {
  return n < 10 ? `0${n}` : `${n}`;
}
function fmtCompact(v: number) {
  if (v >= 1e9) return `${(v / 1e9).toFixed(2)}B`;
  if (v >= 1e6) return `${(v / 1e6).toFixed(2)}M`;
  if (v >= 1e3) return `${(v / 1e3).toFixed(1)}k`;
  return v.toFixed(0);
}
