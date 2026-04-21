import type { Config } from 'tailwindcss';

const config: Config = {
  darkMode: 'class',
  content: ['./app/**/*.{ts,tsx}', './components/**/*.{ts,tsx}'],
  theme: {
    extend: {
      colors: {
        // Energy palette: cool slate base, electric cyan/lime accents.
        ink: {
          50: '#f6f8fb',
          100: '#e9eef5',
          200: '#cdd6e2',
          400: '#7b8aa1',
          500: '#5a6a82',
          600: '#3e4c63',
          700: '#283346',
          800: '#171f2e',
          900: '#0c1220',
          950: '#070b14',
        },
        energy: {
          DEFAULT: '#22e3a4',     // electric green / current
          50:  '#e6fff3',
          100: '#bef9d9',
          400: '#37e7a8',
          500: '#22e3a4',
          600: '#10c585',
          700: '#0a8d5e',
          800: '#085c3f',
          glow: 'rgba(34, 227, 164, 0.35)',
        },
        plasma: {
          DEFAULT: '#34d4ff',     // accent cyan
          500: '#34d4ff',
          600: '#1ea7d3',
        },
        warn: '#f59e0b',
        danger: '#ef4444',
      },
      fontFamily: {
        sans: ['"Inter Variable"', 'Inter', 'system-ui', 'sans-serif'],
        mono: ['"JetBrains Mono"', 'ui-monospace', 'SFMono-Regular', 'monospace'],
      },
      backgroundImage: {
        'grid-fade': 'radial-gradient(circle at 50% 0%, rgba(34,227,164,0.10), transparent 60%)',
        'glass': 'linear-gradient(180deg, rgba(255,255,255,0.04), rgba(255,255,255,0.01))',
      },
      boxShadow: {
        glow: '0 0 0 1px rgba(34,227,164,0.4), 0 6px 30px rgba(34,227,164,0.18)',
        card: '0 1px 0 rgba(255,255,255,0.04) inset, 0 1px 30px rgba(0,0,0,0.35)',
      },
      keyframes: {
        pulseGlow: {
          '0%,100%': { boxShadow: '0 0 0 0 rgba(34,227,164,0.6)' },
          '50%':     { boxShadow: '0 0 0 8px rgba(34,227,164,0)' },
        },
        flow: {
          '0%':   { transform: 'translateX(-100%)' },
          '100%': { transform: 'translateX(100%)' },
        },
      },
      animation: {
        pulseGlow: 'pulseGlow 2.4s ease-in-out infinite',
        flow:      'flow 1.6s linear infinite',
      },
    },
  },
  plugins: [],
};
export default config;
