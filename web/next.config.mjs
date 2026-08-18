import createNextIntlPlugin from 'next-intl/plugin';

const withNextIntl = createNextIntlPlugin('./i18n/request.ts');

/** @type {import('next').NextConfig} */
const nextConfig = {
  reactStrictMode: true,
  poweredByHeader: false,
  compress: true,
  experimental: {
    optimizePackageImports: ['lucide-react', 'date-fns'],
  },
  async rewrites() {
    const api = process.env.NEXT_PUBLIC_API_URL || 'http://localhost:8080';
    return [
      { source: '/api-proxy/:path*', destination: `${api}/api/v1/:path*` },
    ];
  },
  // Old 22-module routes → the 9 native-module pages (or home when the module
  // no longer exists on-chain).
  async redirects() {
    const r = (source, destination) => ({ source, destination, permanent: false });
    return [
      r('/did', '/identity'),
      r('/did/:path*', '/identity'),
      r('/sanctions', '/identity'),
      r('/policy', '/identity'),
      r('/audit', '/identity'),
      r('/meter', '/assethub'),
      r('/meter/:path*', '/assethub'),
      r('/oracle', '/assethub'),
      r('/device', '/assethub'),
      r('/dataslash', '/assethub'),
      r('/energy', '/assethub'),
      r('/stablecoin', '/stableusd'),
      r('/stablecoin/:path*', '/stableusd'),
      r('/rwa', '/rwatoken'),
      r('/rwa/:path*', '/rwatoken'),
      r('/auction', '/market'),
      r('/auction/:path*', '/market'),
      r('/clearing', '/market'),
      r('/escrow', '/market'),
      r('/escrow/:path*', '/market'),
      r('/scheduler', '/automation'),
      r('/streampay', '/automation'),
      r('/contract-module', '/automation'),
      r('/carbon', '/'),
      r('/cfe247', '/'),
      r('/dispute', '/'),
      r('/mrv', '/'),
      r('/eac', '/'),
      r('/eac/:path*', '/'),
      r('/module/:path*', '/'),
    ];
  },
};
export default withNextIntl(nextConfig);
