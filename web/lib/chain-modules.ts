// Config for EnergyChain's 9 native modules. Each module renders a tabbed list
// page (state tables + an activity feed) plus bespoke entity detail pages.

export type ColKind =
  | 'addr'
  | 'tx'
  | 'height'
  | 'time'
  | 'amount'
  | 'bool'
  | 'badge'
  | 'text'
  | 'entity';

export type Col = {
  key: string;
  label: string;
  kind?: ColKind;
  /** for kind 'entity': the entity kind used to build the detail href */
  entity?: string;
  /**
   * for kind 'amount': how to scale the stored base-unit integer into human
   * units. 'entity' uses the row's own `decimals` field; 'settlement' uses
   * the settlement stablecoin scale. Omit for unit-less counts (raw int).
   */
  dec?: 'entity' | 'settlement';
};

export type NativeTab = {
  id: string;
  label: string;
  /** API path under /api/v1, e.g. "identity/accounts" */
  apiKey: string;
  columns: Col[];
};

export type NativeModule = {
  slug: string;
  title: string;
  short: string;
  description: string;
  tabs: NativeTab[];
};

const TIME: Col = { key: 'block_time', label: 'Time', kind: 'time' };
const HEIGHT: Col = { key: 'height', label: 'Block', kind: 'height' };
const TX: Col = { key: 'tx_hash', label: 'Tx', kind: 'tx' };

const ACTIVITY_COLS = (extra: Col[] = []): Col[] => [
  { key: 'event_type', label: 'Event', kind: 'badge' },
  { key: 'action', label: 'Action', kind: 'text' },
  ...extra,
  TX,
  HEIGHT,
  TIME,
];

export const NATIVE_MODULES: NativeModule[] = [
  {
    slug: 'identity',
    title: 'Identity',
    short: 'Identity',
    description: 'On-chain DID / KYC accounts, sanction lists, compliance policies and registrars.',
    tabs: [
      {
        id: 'accounts',
        label: 'Accounts',
        apiKey: 'identity/accounts',
        columns: [
          { key: 'address', label: 'Address', kind: 'entity', entity: 'identity' },
          { key: 'did', label: 'DID', kind: 'text' },
          { key: 'kyc_cleared', label: 'KYC', kind: 'bool' },
          { key: 'accredited', label: 'Accredited', kind: 'bool' },
          { key: 'jurisdiction', label: 'Jurisdiction', kind: 'text' },
          { key: 'status', label: 'Status', kind: 'badge' },
          HEIGHT,
        ],
      },
      {
        id: 'sanctions',
        label: 'Sanctions',
        apiKey: 'identity/sanctions',
        columns: [
          { key: 'address', label: 'Address', kind: 'addr' },
          { key: 'list_source', label: 'List', kind: 'text' },
          { key: 'reason', label: 'Reason', kind: 'text' },
          { key: 'active', label: 'Active', kind: 'bool' },
          HEIGHT,
        ],
      },
      {
        id: 'policies',
        label: 'Policies',
        apiKey: 'identity/policies',
        columns: [
          { key: 'id', label: 'Policy', kind: 'text' },
          { key: 'owner', label: 'Owner', kind: 'addr' },
          { key: 'require_kyc', label: 'Req KYC', kind: 'bool' },
          { key: 'require_accredited', label: 'Req Accr', kind: 'bool' },
          { key: 'paused', label: 'Paused', kind: 'bool' },
          HEIGHT,
        ],
      },
      { id: 'activity', label: 'Activity', apiKey: 'identity/activity', columns: ACTIVITY_COLS([{ key: 'subject', label: 'Subject', kind: 'text' }]) },
    ],
  },
  {
    slug: 'assethub',
    title: 'AssetHub',
    short: 'AssetHub',
    description: 'Data providers, IoT devices, metered readings and the oracle topic registry.',
    tabs: [
      {
        id: 'providers',
        label: 'Providers',
        apiKey: 'assethub/providers',
        columns: [
          { key: 'address', label: 'Address', kind: 'entity', entity: 'assethub_provider' },
          { key: 'role', label: 'Role', kind: 'badge' },
          { key: 'display_name', label: 'Name', kind: 'text' },
          { key: 'bond', label: 'Bond', kind: 'amount' },
          { key: 'status', label: 'Status', kind: 'badge' },
          HEIGHT,
        ],
      },
      {
        id: 'devices',
        label: 'Devices',
        apiKey: 'assethub/devices',
        columns: [
          { key: 'id', label: 'Device', kind: 'entity', entity: 'assethub_device' },
          { key: 'operator', label: 'Operator', kind: 'addr' },
          { key: 'device_type', label: 'Type', kind: 'badge' },
          { key: 'jurisdiction', label: 'Jurisdiction', kind: 'text' },
          { key: 'status', label: 'Status', kind: 'badge' },
          HEIGHT,
        ],
      },
      {
        id: 'readings',
        label: 'Readings',
        apiKey: 'assethub/readings',
        columns: [
          { key: 'device_id', label: 'Device', kind: 'entity', entity: 'assethub_device' },
          { key: 'provider', label: 'Provider', kind: 'addr' },
          { key: 'unit', label: 'Unit', kind: 'text' },
          { key: 'iot_value', label: 'IoT', kind: 'amount' },
          { key: 'operational_value', label: 'Operational', kind: 'amount' },
          { key: 'verified', label: 'Verified', kind: 'bool' },
          TX,
          HEIGHT,
          TIME,
        ],
      },
      {
        id: 'topics',
        label: 'Oracle Topics',
        apiKey: 'assethub/topics',
        columns: [
          { key: 'id', label: 'Topic', kind: 'text' },
          { key: 'description', label: 'Description', kind: 'text' },
          { key: 'value', label: 'Value', kind: 'amount' },
          { key: 'source_count', label: 'Sources', kind: 'text' },
          HEIGHT,
        ],
      },
      { id: 'activity', label: 'Activity', apiKey: 'assethub/activity', columns: ACTIVITY_COLS([{ key: 'subject', label: 'Subject', kind: 'text' }]) },
    ],
  },
  {
    slug: 'stableusd',
    title: 'StableUSD',
    short: 'StableUSD',
    description: 'Multi-denom compliant stablecoin: denoms, supply, transfers, compliance and redemptions.',
    tabs: [
      {
        id: 'denoms',
        label: 'Denoms',
        apiKey: 'stableusd/denoms',
        columns: [
          { key: 'id', label: 'Denom', kind: 'entity', entity: 'stableusd_denom' },
          { key: 'symbol', label: 'Symbol', kind: 'text' },
          { key: 'decimals', label: 'Decimals', kind: 'text' },
          { key: 'peg_currency', label: 'Peg', kind: 'text' },
          { key: 'admin', label: 'Admin', kind: 'addr' },
          { key: 'status', label: 'Status', kind: 'badge' },
          HEIGHT,
        ],
      },
      {
        id: 'redemptions',
        label: 'Redemptions',
        apiKey: 'stableusd/redemptions',
        columns: [
          { key: 'id', label: 'ID', kind: 'text' },
          { key: 'denom_id', label: 'Denom', kind: 'entity', entity: 'stableusd_denom' },
          { key: 'holder', label: 'Holder', kind: 'addr' },
          { key: 'amount', label: 'Amount', kind: 'amount', dec: 'settlement' },
          { key: 'status', label: 'Status', kind: 'badge' },
          HEIGHT,
        ],
      },
      {
        id: 'events',
        label: 'Events',
        apiKey: 'stableusd/events',
        columns: ACTIVITY_COLS([
          { key: 'denom', label: 'Denom', kind: 'entity', entity: 'stableusd_denom' },
          { key: 'addr_from', label: 'From', kind: 'addr' },
          { key: 'addr_to', label: 'To', kind: 'addr' },
          { key: 'amount', label: 'Amount', kind: 'amount', dec: 'settlement' },
        ]),
      },
    ],
  },
  {
    slug: 'rwatoken',
    title: 'RWA Token',
    short: 'RWA',
    description: 'Compliant real-world-asset tokens: supply, transfers, snapshots, distributions and redemptions.',
    tabs: [
      {
        id: 'tokens',
        label: 'Tokens',
        apiKey: 'rwatoken/tokens',
        columns: [
          { key: 'id', label: 'Token', kind: 'entity', entity: 'rwatoken' },
          { key: 'symbol', label: 'Symbol', kind: 'text' },
          { key: 'name', label: 'Name', kind: 'text' },
          { key: 'asset_class', label: 'Class', kind: 'badge' },
          { key: 'admin', label: 'Admin', kind: 'addr' },
          { key: 'status', label: 'Status', kind: 'badge' },
          HEIGHT,
        ],
      },
      {
        id: 'distributions',
        label: 'Distributions',
        apiKey: 'rwatoken/distributions',
        columns: [
          { key: 'id', label: 'ID', kind: 'text' },
          { key: 'token_id', label: 'Token', kind: 'entity', entity: 'rwatoken' },
          { key: 'snapshot_id', label: 'Snapshot', kind: 'text' },
          { key: 'total_amount', label: 'Total', kind: 'amount', dec: 'settlement' },
          HEIGHT,
        ],
      },
      {
        id: 'redemptions',
        label: 'Redemptions',
        apiKey: 'rwatoken/redemptions',
        columns: [
          { key: 'id', label: 'ID', kind: 'text' },
          { key: 'token_id', label: 'Token', kind: 'entity', entity: 'rwatoken' },
          { key: 'holder', label: 'Holder', kind: 'addr' },
          { key: 'units', label: 'Units', kind: 'amount' },
          { key: 'payout', label: 'Payout', kind: 'amount', dec: 'settlement' },
          { key: 'status', label: 'Status', kind: 'badge' },
          HEIGHT,
        ],
      },
      {
        id: 'activity',
        label: 'Activity',
        apiKey: 'rwatoken/activity',
        columns: ACTIVITY_COLS([
          { key: 'token_id', label: 'Token', kind: 'entity', entity: 'rwatoken' },
          { key: 'addr_from', label: 'From', kind: 'addr' },
          { key: 'addr_to', label: 'To', kind: 'addr' },
          { key: 'amount', label: 'Amount', kind: 'amount' },
        ]),
      },
    ],
  },
  {
    slug: 'offering',
    title: 'Offering',
    short: 'Offering',
    description: 'Initial RWA Offerings (IRO): primary issuance, subscriptions, tranches and refunds.',
    tabs: [
      {
        id: 'offerings',
        label: 'Offerings',
        apiKey: 'offering/offerings',
        columns: [
          { key: 'id', label: 'Offering', kind: 'entity', entity: 'offering' },
          { key: 'token_id', label: 'Token', kind: 'entity', entity: 'rwatoken' },
          { key: 'issuer', label: 'Issuer', kind: 'addr' },
          { key: 'unit_price', label: 'Unit Price', kind: 'amount', dec: 'settlement' },
          { key: 'raised', label: 'Raised', kind: 'amount', dec: 'settlement' },
          { key: 'status', label: 'Status', kind: 'badge' },
          HEIGHT,
        ],
      },
      {
        id: 'subscriptions',
        label: 'Subscriptions',
        apiKey: 'offering/subscriptions',
        columns: [
          { key: 'offering_id', label: 'Offering', kind: 'entity', entity: 'offering' },
          { key: 'investor', label: 'Investor', kind: 'addr' },
          { key: 'contributed', label: 'Contributed', kind: 'amount', dec: 'settlement' },
          { key: 'units', label: 'Units', kind: 'amount' },
          HEIGHT,
        ],
      },
      {
        id: 'activity',
        label: 'Activity',
        apiKey: 'offering/activity',
        columns: ACTIVITY_COLS([
          { key: 'offering_id', label: 'Offering', kind: 'entity', entity: 'offering' },
          { key: 'investor', label: 'Investor', kind: 'addr' },
          { key: 'amount', label: 'Amount', kind: 'amount', dec: 'settlement' },
        ]),
      },
    ],
  },
  {
    slug: 'mincast',
    title: 'Mincast',
    short: 'Mincast',
    description: 'Dynamic floor-price market maker: markets, mint/melt trades, treasury and yield invests.',
    tabs: [
      {
        id: 'markets',
        label: 'Markets',
        apiKey: 'mincast/markets',
        columns: [
          { key: 'id', label: 'Market', kind: 'entity', entity: 'mincast' },
          { key: 'denom', label: 'Denom', kind: 'text' },
          { key: 'name', label: 'Name', kind: 'text' },
          { key: 'floor_price', label: 'Floor Price', kind: 'amount', dec: 'settlement' },
          { key: 'status', label: 'Status', kind: 'badge' },
          HEIGHT,
        ],
      },
      {
        id: 'invests',
        label: 'Invests',
        apiKey: 'mincast/invests',
        columns: [
          { key: 'id', label: 'ID', kind: 'text' },
          { key: 'market_id', label: 'Market', kind: 'entity', entity: 'mincast' },
          { key: 'investor', label: 'Investor', kind: 'addr' },
          { key: 'principal_units', label: 'Principal', kind: 'amount' },
          { key: 'apy_bps', label: 'APY (bps)', kind: 'text' },
          { key: 'status', label: 'Status', kind: 'badge' },
          HEIGHT,
        ],
      },
      {
        id: 'activity',
        label: 'Activity',
        apiKey: 'mincast/activity',
        columns: ACTIVITY_COLS([
          { key: 'market_id', label: 'Market', kind: 'entity', entity: 'mincast' },
          { key: 'account', label: 'Account', kind: 'addr' },
          { key: 'amount', label: 'Amount', kind: 'amount' },
        ]),
      },
    ],
  },
  {
    slug: 'market',
    title: 'Market',
    short: 'Market',
    description: 'Frequent batch-auction FX market: markets, limit orders and clearing prints.',
    tabs: [
      {
        id: 'markets',
        label: 'Markets',
        apiKey: 'market/markets',
        columns: [
          { key: 'id', label: 'Market', kind: 'entity', entity: 'market' },
          { key: 'base_denom', label: 'Base', kind: 'text' },
          { key: 'quote_denom', label: 'Quote', kind: 'text' },
          { key: 'fee_bps', label: 'Fee (bps)', kind: 'text' },
          { key: 'last_clearing_price', label: 'Last Price', kind: 'amount' },
          { key: 'status', label: 'Status', kind: 'badge' },
          HEIGHT,
        ],
      },
      {
        id: 'orders',
        label: 'Orders',
        apiKey: 'market/orders',
        columns: [
          { key: 'id', label: 'Order', kind: 'text' },
          { key: 'market_id', label: 'Market', kind: 'entity', entity: 'market' },
          { key: 'owner', label: 'Owner', kind: 'addr' },
          { key: 'side', label: 'Side', kind: 'badge' },
          { key: 'price', label: 'Price', kind: 'amount' },
          { key: 'quantity', label: 'Qty', kind: 'amount' },
          { key: 'status', label: 'Status', kind: 'badge' },
          HEIGHT,
        ],
      },
      {
        id: 'clears',
        label: 'Clears',
        apiKey: 'market/clears',
        columns: [
          { key: 'market_id', label: 'Market', kind: 'entity', entity: 'market' },
          { key: 'price', label: 'Price', kind: 'amount' },
          { key: 'qty', label: 'Qty', kind: 'amount' },
          HEIGHT,
          TIME,
        ],
      },
      {
        id: 'activity',
        label: 'Activity',
        apiKey: 'market/activity',
        columns: ACTIVITY_COLS([
          { key: 'market_id', label: 'Market', kind: 'entity', entity: 'market' },
          { key: 'owner', label: 'Owner', kind: 'addr' },
          { key: 'side', label: 'Side', kind: 'badge' },
          { key: 'price', label: 'Price', kind: 'amount' },
          { key: 'qty', label: 'Qty', kind: 'amount' },
        ]),
      },
    ],
  },
  {
    slug: 'automation',
    title: 'Automation',
    short: 'Automation',
    description: 'On-chain cron schedules and streaming payments.',
    tabs: [
      {
        id: 'schedules',
        label: 'Schedules',
        apiKey: 'automation/schedules',
        columns: [
          { key: 'id', label: 'Schedule', kind: 'entity', entity: 'automation_schedule' },
          { key: 'creator', label: 'Creator', kind: 'addr' },
          { key: 'action_kind', label: 'Action', kind: 'badge' },
          { key: 'runs_done', label: 'Runs', kind: 'text' },
          { key: 'status', label: 'Status', kind: 'badge' },
          HEIGHT,
        ],
      },
      {
        id: 'streams',
        label: 'Streams',
        apiKey: 'automation/streams',
        columns: [
          { key: 'id', label: 'Stream', kind: 'entity', entity: 'automation_stream' },
          { key: 'sender', label: 'Sender', kind: 'addr' },
          { key: 'receiver', label: 'Receiver', kind: 'addr' },
          { key: 'deposit', label: 'Deposit', kind: 'amount' },
          { key: 'withdrawn', label: 'Withdrawn', kind: 'amount' },
          { key: 'status', label: 'Status', kind: 'badge' },
          HEIGHT,
        ],
      },
      {
        id: 'activity',
        label: 'Activity',
        apiKey: 'automation/activity',
        columns: ACTIVITY_COLS([
          { key: 'addr_from', label: 'From', kind: 'addr' },
          { key: 'addr_to', label: 'To', kind: 'addr' },
          { key: 'amount', label: 'Amount', kind: 'amount' },
        ]),
      },
    ],
  },
  {
    slug: 'bridge',
    title: 'Bridge',
    short: 'Bridge',
    description: 'Threshold-signature cross-chain asset bridge: chains, assets, inbound and outbound transfers.',
    tabs: [
      {
        id: 'chains',
        label: 'Chains',
        apiKey: 'bridge/chains',
        columns: [
          { key: 'id', label: 'Chain', kind: 'entity', entity: 'bridge_chain' },
          { key: 'name', label: 'Name', kind: 'text' },
          { key: 'chain_ref', label: 'Ref', kind: 'text' },
          { key: 'threshold', label: 'Threshold', kind: 'text' },
          { key: 'status', label: 'Status', kind: 'badge' },
          HEIGHT,
        ],
      },
      {
        id: 'assets',
        label: 'Assets',
        apiKey: 'bridge/assets',
        columns: [
          { key: 'id', label: 'Asset', kind: 'text' },
          { key: 'denom', label: 'Denom', kind: 'text' },
          { key: 'status', label: 'Status', kind: 'badge' },
          HEIGHT,
        ],
      },
      {
        id: 'inbound',
        label: 'Inbound',
        apiKey: 'bridge/inbound',
        columns: [
          { key: 'id', label: 'Inbound', kind: 'entity', entity: 'bridge_inbound' },
          { key: 'src_chain_id', label: 'Src Chain', kind: 'text' },
          { key: 'recipient', label: 'Recipient', kind: 'addr' },
          { key: 'amount', label: 'Amount', kind: 'amount' },
          { key: 'status', label: 'Status', kind: 'badge' },
          HEIGHT,
        ],
      },
      {
        id: 'outbound',
        label: 'Outbound',
        apiKey: 'bridge/outbound',
        columns: [
          { key: 'nonce', label: 'Nonce', kind: 'text' },
          { key: 'sender', label: 'Sender', kind: 'addr' },
          { key: 'amount', label: 'Amount', kind: 'amount' },
          { key: 'dest_chain_id', label: 'Dest Chain', kind: 'text' },
          { key: 'dest_addr', label: 'Dest Addr', kind: 'text' },
          HEIGHT,
        ],
      },
      {
        id: 'activity',
        label: 'Activity',
        apiKey: 'bridge/activity',
        columns: ACTIVITY_COLS([
          { key: 'chain_id', label: 'Chain', kind: 'text' },
          { key: 'nonce', label: 'Nonce', kind: 'text' },
          { key: 'inbound_id', label: 'Inbound', kind: 'entity', entity: 'bridge_inbound' },
          { key: 'amount', label: 'Amount', kind: 'amount' },
        ]),
      },
    ],
  },
];

export function moduleBySlug(slug: string): NativeModule | undefined {
  return NATIVE_MODULES.find((m) => m.slug === slug);
}

// nativeEntityHref maps an entity kind + id to its detail page URL. Keep in
// sync with the API's entitySearchHref and the app/ route layout.
export function nativeEntityHref(kind: string, id: string): string | null {
  if (!id) return null;
  const e = encodeURIComponent(id);
  switch (kind) {
    case 'identity':
      return `/identity/${e}`;
    case 'assethub_device':
      return `/assethub/device/${e}`;
    case 'assethub_provider':
      return `/assethub/provider/${e}`;
    case 'stableusd_denom':
      return `/stableusd/${e}`;
    case 'rwatoken':
      return `/rwatoken/${e}`;
    case 'offering':
      return `/offering/${e}`;
    case 'mincast':
      return `/mincast/${e}`;
    case 'market':
      return `/market/${e}`;
    case 'automation_stream':
      return `/automation/stream/${e}`;
    case 'automation_schedule':
      return `/automation/schedule/${e}`;
    case 'bridge_inbound':
      return `/bridge/inbound/${e}`;
    case 'bridge_chain':
      return `/bridge/${e}`;
  }
  return null;
}
