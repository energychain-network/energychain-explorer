/**
 * Sparkline — tiny inline SVG line meant to live inside a Stat card. No axis,
 * no tooltip; just shape. Designed to render at ~120x32 px and be cheap enough
 * to drop into every card on the homepage without performance worry.
 */

export function Sparkline({
  values,
  width = 120,
  height = 32,
  color = '#22c55e',
  area = true,
  className,
}: {
  values: number[];
  width?: number;
  height?: number;
  color?: string;
  area?: boolean;
  className?: string;
}) {
  if (!values.length) {
    return <div style={{ width, height }} className={className} />;
  }
  const max = Math.max(...values, 1);
  const min = Math.min(...values, 0);
  const range = max - min || 1;
  const xs = values.length > 1 ? width / (values.length - 1) : width;
  const yOf = (v: number) => height - ((v - min) / range) * height;
  const line = values
    .map((v, i) => `${i === 0 ? 'M' : 'L'} ${i * xs} ${yOf(v)}`)
    .join(' ');
  const fill = `${line} L ${(values.length - 1) * xs} ${height} L 0 ${height} Z`;
  return (
    <svg width={width} height={height} className={className}>
      <defs>
        <linearGradient id={`sp-${color}`} x1="0" x2="0" y1="0" y2="1">
          <stop offset="0%" stopColor={color} stopOpacity="0.45" />
          <stop offset="100%" stopColor={color} stopOpacity="0" />
        </linearGradient>
      </defs>
      {area && <path d={fill} fill={`url(#sp-${color})`} />}
      <path d={line} fill="none" stroke={color} strokeWidth={1.4} />
    </svg>
  );
}
