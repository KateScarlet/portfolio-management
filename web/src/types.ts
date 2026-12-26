import type { LucideIcon } from "lucide-react"
import {
  CandlestickChart,
  ScrollText,
  Banknote,
  Cuboid,
  Bitcoin,
  Building2,
  Layers,
} from "lucide-react"

export type AssetId =
  | "stocks"
  | "bonds"
  | "cash"
  | "commodities"
  | "crypto"
  | "real_estate"
  | "other"

export const ASSET_ORDER: AssetId[] = [
  "stocks",
  "bonds",
  "cash",
  "commodities",
  "crypto",
  "real_estate",
  "other",
]

export const CORE_DEFAULT_ASSETS: ReadonlySet<AssetId> = new Set([
  "stocks",
  "bonds",
  "cash",
  "commodities",
])

export function createZeroAssetRecord(): Record<AssetId, string> {
  return {
    stocks: "0",
    bonds: "0",
    cash: "0",
    commodities: "0",
    crypto: "0",
    real_estate: "0",
    other: "0",
  }
}

export interface AvailableFund {
  currency: string
  amount: string
}

export interface FundTransaction {
  id: string
  userId: string
  portfolioId: string
  type:
    | "transfer_in"
    | "transfer_out"
    | "transfer"
    | "convert"
    | "buy"
    | "sell"
    | "dividend_cash"
    | "dividend_reinvest"
    | "delete"
    | "delete_refund"
    | "delete_deduct"
    | "adjust_refund"
    | "adjust_deduct"
  amount: string
  currency: string
  targetPortfolioId?: string
  targetAmount?: string
  targetCurrency?: string
  exchangeRate?: string
  holdingId?: string
  note?: string
  createdAt: string
}

export interface UserInfo {
  id: string
  username: string
  role: "admin" | "user"
}

export interface Portfolio {
  id: string
  userId: string
  name: string
  description?: string
  isDefault: boolean
  createdAt: string
}

export type AccountManagementType = "manual" | "api"
export type AccountSyncMode = "snapshot" | "transactions"
export type AccountSyncStatus = "idle" | "syncing" | "success" | "partial" | "error"

export interface CredentialFieldOption {
  value: string
  label: string
}

export interface CredentialFieldSpec {
  key: string
  label: string
  required: boolean
  secret: boolean
  placeholder?: string
  defaultValue?: string
  multiple?: boolean
  options?: CredentialFieldOption[]
}

export interface AccountProvider {
  id: string
  displayName: string
  description?: string
  credentialFields: CredentialFieldSpec[]
  supportedSyncModes: AccountSyncMode[]
  defaultSyncMode: AccountSyncMode
  supportsOAuth?: boolean
  oauthFlow?: "callback" | "scan"
}

export interface AccountSyncSummary {
  provider: string
  targetPortfolioId: string
  credentialsHint?: string
  syncMode: AccountSyncMode
  syncIntervalMinutes: number
  enabled: boolean
  status: AccountSyncStatus
  lastSyncedAt?: string
  lastError?: string
  optionValues?: Record<string, string>
}

export interface Account {
  id: string
  userId: string
  name: string
  description?: string
  broker?: string
  managementType?: AccountManagementType
  syncConfig?: AccountSyncSummary
  isDefault: boolean
  createdAt: string
}

export interface HoldingWithAccount extends Holding {
  accountName: string
  accountManagementType?: AccountManagementType
}

export interface MergedHoldingAccount {
  holdingId: string
  accountId: string
  accountName: string
  shares: string
  cost: string
  value: string
  hidden?: boolean
  lots?: HoldingLot[]
  tags?: Tag[]
}

export interface MergedHolding extends Holding {
  accounts: MergedHoldingAccount[]
}

export interface PortfolioSummaryItem {
  id: string
  name: string
  total: string
  principal: string
  assets: Partial<Record<AssetId, string>>
}

export interface PortfolioSummary {
  total: string
  principal: string
  holdingsTotal?: string
  assets: Partial<Record<AssetId, string>>
  portfolios: PortfolioSummaryItem[]
  tags?: TagSummaryItem[]
  untagged?: TagUntaggedSummary
  groupUntagged?: Record<string, TagUntaggedSummary>
}

export interface AssetInfo {
  id: AssetId
  name: string
  description: string
  color: string
  targetPct: number
  icon: LucideIcon
}

export interface HoldingLot {
  id: string
  type?: string // 'sell' for sell records, 'valuation' for valuation adjustments, empty/undefined for buy
  date: string
  shares: string
  costPrice?: string
  cost?: string
  valueAdded?: string
  fee?: string // 手续费
  source?: "trade" | "dividend_reinvest" | "valuation" | "api_sync" | "api_cost_override"
}

export interface Holding {
  id: string
  portfolioId?: string
  assetId: AssetId
  symbol: string // empty if manual value
  name?: string
  market?: string // e.g. "US", "CN", "HK", "FUND", "COMMODITY_CN", "COMMODITY_INTL", "CRYPTO"
  currency: string
  shares: string
  price: string
  costPrice?: string // Avg cost per share for calculated holdings
  value: string // Current total value
  cost?: string // Net investment
  totalDividends?: string // 累计分红金额
  hidden?: boolean // 是否隐藏（仅 API 托管账户支持）
  date?: string // Original purchase date for the lot being added
  fee?: string // 手续费（仅用于创建时传递）
  lots?: HoldingLot[]
  tags?: Tag[]
  tagIds?: string[] // 仅用于创建时传递初始标签
  accountId: string // 所属账户ID
}

export interface HoldingSnapshot {
  assetId: AssetId
  symbol: string
  name: string
  currency: string
  shares: string
  price: string
  costPrice: string
  value: string
  cost: string
}

export type SnapshotFrequency = "off" | "daily" | "weekly" | "monthly"
export type SnapshotSource = "manual" | "auto"

export interface PortfolioRecord {
  id: string
  timestamp: string | number
  assets: Partial<Record<AssetId, string>>
  holdings: HoldingSnapshot[]
  total: string
  principal: string
  currency?: string
  source?: SnapshotSource
}

export interface SnapshotStatus {
  enabled: boolean
  frequency: SnapshotFrequency
  nextRunAt?: string
  lastRunAt?: string
  lastError?: string
  running: boolean
}

export type ColorScheme = "green-up" | "red-up"

export interface Settings {
  driftThreshold: number // 漂移阈值百分比，如 5 表示 5%
  syncInterval: number // 同步间隔（分钟），0 = 关闭
  colorScheme: ColorScheme // 红涨绿跌 or 绿涨红跌
  displayCurrency: string // 显示币种，如 "CNY"、"USD"
  // Scheduled auto snapshots
  snapshotFrequency: SnapshotFrequency
  snapshotTime: string // "HH:MM"
  snapshotWeekday: number // 0 (周日) - 6 (周六)
  snapshotDayOfMonth: number // 1 - 31（31 表示月末）
  snapshotTimezone: string // IANA 时区
  snapshotSyncBefore: boolean // 快照前是否先同步行情
  // Target allocation
  targetStocks: number
  targetBonds: number
  targetCash: number
  targetCommodities: number
  targetCrypto: number
  targetRealEstate: number
  targetOther: number
  // Telegram
  telegramBotToken: string
  telegramChatID: string
  telegramEnabled: boolean
  telegramPriceAlert: boolean
  telegramDriftAlert: boolean
  telegramSummary: boolean
  telegramPriceThreshold: number // 价格波动阈值百分比
  telegramSummaryInterval: string // "daily" | "weekly" | "off"
  // Bark
  barkDeviceKey: string
  barkServerURL: string
  barkEnabled: boolean
  barkPriceAlert: boolean
  barkDriftAlert: boolean
  barkSummary: boolean
  barkPriceThreshold: number
  barkSummaryInterval: string // "daily" | "weekly" | "off"
}

export const ASSET_TARGET_KEYS: Record<AssetId, keyof Settings> = {
  stocks: "targetStocks",
  bonds: "targetBonds",
  cash: "targetCash",
  commodities: "targetCommodities",
  crypto: "targetCrypto",
  real_estate: "targetRealEstate",
  other: "targetOther",
}

export const DEFAULT_SETTINGS: Settings = {
  driftThreshold: 5,
  syncInterval: 30,
  colorScheme: "green-up",
  displayCurrency: "CNY",
  snapshotFrequency: "off",
  snapshotTime: "21:00",
  snapshotWeekday: 5,
  snapshotDayOfMonth: 31,
  snapshotTimezone: "Asia/Shanghai",
  snapshotSyncBefore: true,
  targetStocks: 25,
  targetBonds: 25,
  targetCash: 25,
  targetCommodities: 25,
  targetCrypto: 0,
  targetRealEstate: 0,
  targetOther: 0,
  telegramBotToken: "",
  telegramChatID: "",
  telegramEnabled: false,
  telegramPriceAlert: true,
  telegramDriftAlert: true,
  telegramSummary: true,
  telegramPriceThreshold: 5,
  telegramSummaryInterval: "daily",
  barkDeviceKey: "",
  barkServerURL: "",
  barkEnabled: false,
  barkPriceAlert: true,
  barkDriftAlert: true,
  barkSummary: true,
  barkPriceThreshold: 5,
  barkSummaryInterval: "daily",
}

export interface SyncStatus {
  lastSyncAt: string // ISO timestamp
  lastSyncErr?: string
  syncing: boolean
}

export type RestoreMode = "replace" | "merge"
export type CsvExportType = "holdings" | "lots" | "transactions" | "dividends" | "records"

export interface BackupMetadata {
  formatVersion: number
  app: string
  exportedAt: string
  username: string
  includesSecrets: boolean
}

export interface BackupCounts {
  portfolios: number
  accounts: number
  holdings: number
  holdingLots: number
  dividends: number
  availableFunds: number
  fundTransactions: number
  records: number
  settings: number
  tags?: number
  holdingTags?: number
  portfolioTagTargets?: number
}

export interface RestoreResult {
  dryRun: boolean
  mode: RestoreMode
  metadata: BackupMetadata
  counts: BackupCounts
  warnings: string[]
}

export interface CSVImportRow {
  rowNumber: number
  action: "create" | "merge" | "error"
  assetId: string
  symbol: string
  name: string
  market: string
  accountName: string
  currency: string
  shares: string
  price: string
  costPrice: string
  cost: string
  value: string
  fee: string
  date: string
  error?: string
}

export interface CSVImportResult {
  dryRun: boolean
  totalRows: number
  validRows: number
  createCount: number
  mergeCount: number
  errorCount: number
  newAccounts: string[]
  rows: CSVImportRow[]
}

export const ASSET_DEFINITIONS: Record<AssetId, AssetInfo> = {
  stocks: {
    id: "stocks",
    name: "股票",
    description: "提供高增长潜力（如VTI, SPY）",
    color: "#1A1A1A", // black
    targetPct: 25,
    icon: CandlestickChart,
  },
  bonds: {
    id: "bonds",
    name: "债券",
    description: "提供通货紧缩保护（如TLT）",
    color: "#868E96", // gray
    targetPct: 25,
    icon: ScrollText,
  },
  cash: {
    id: "cash",
    name: "现金",
    description: "提供流动性和衰退保护（如SHV, 货基）",
    color: "#E9ECEF", // silver/cash
    targetPct: 25,
    icon: Banknote,
  },
  commodities: {
    id: "commodities",
    name: "商品",
    description: "提供通货膨胀保护（如黄金, 能源, 农产品等）",
    color: "#D4AF37",
    targetPct: 25,
    icon: Cuboid,
  },
  crypto: {
    id: "crypto",
    name: "加密货币",
    description: "高波动数字资产（如 BTC, ETH 等）",
    color: "#F97316",
    targetPct: 0,
    icon: Bitcoin,
  },
  real_estate: {
    id: "real_estate",
    name: "房地产/REITs",
    description: "公募/海外 REITs 与不动产估值",
    color: "#0F766E",
    targetPct: 0,
    icon: Building2,
  },
  other: {
    id: "other",
    name: "其他",
    description: "另类资产、衍生品、私募或保单现金价值等",
    color: "#6366F1",
    targetPct: 0,
    icon: Layers,
  },
}

export const COMMODITY_CN_SYMBOLS = [
  { symbol: "au9999", name: "黄金9999" },
  { symbol: "agtd", name: "白银T+D" },
  { symbol: "scm", name: "原油" },
  { symbol: "cum", name: "沪铜" },
] as const

export const COMMODITY_INTL_SYMBOLS = [
  { symbol: "GC=F", name: "黄金" },
  { symbol: "SI=F", name: "白银" },
  { symbol: "CL=F", name: "原油 (WTI)" },
  { symbol: "NG=F", name: "天然气" },
  { symbol: "HG=F", name: "铜" },
] as const

export const COMMODITY_SYMBOLS = [...COMMODITY_CN_SYMBOLS, ...COMMODITY_INTL_SYMBOLS] as const

export const CRYPTO_SYMBOLS = [
  { symbol: "BTC-USD", name: "Bitcoin" },
  { symbol: "ETH-USD", name: "Ethereum" },
  { symbol: "BNB-USD", name: "BNB" },
  { symbol: "SOL-USD", name: "SOL" },
  { symbol: "XRP-USD", name: "XRP" },
  { symbol: "DOGE-USD", name: "Dogecoin" },
  { symbol: "ADA-USD", name: "Cardano" },
  { symbol: "DOT-USD", name: "Polkadot" },
  { symbol: "AVAX-USD", name: "Avalanche" },
  { symbol: "LINK-USD", name: "Chainlink" },
] as const

export const MARKET_OPTIONS = [
  { code: "US", name: "美股" },
  { code: "CN", name: "A股" },
  { code: "HK", name: "港股" },
  { code: "FUND", name: "场外基金" },
  { code: "COMMODITY_CN", name: "商品(国内)" },
  { code: "COMMODITY_INTL", name: "商品(国际)" },
  { code: "CRYPTO", name: "加密货币" },
  { code: "EXCHANGE", name: "汇率" },
] as const

export interface MarketSourceConfig {
  available: Record<string, string[]>
  config: Record<string, string[]> | null
  sourceNames: Record<string, string>
}

export interface SourceTestResult {
  success: boolean
  name?: string
  price?: string
  currency?: string
  rate?: string
  latency?: number
  error?: string
  symbol?: string
}

export interface TestSourcesResult {
  results: Record<string, SourceTestResult>
}

export interface SourceTestComplete {
  total: number
  success: number
  failed: number
}

export interface Dividend {
  id: string
  userId: string
  portfolioId: string
  holdingId: string
  type: "cash" | "reinvest"
  grossAmount: string
  taxAmount: string
  netAmount: string
  currency: string
  paymentDate: string
  sharesAtPayment: string
  reinvestmentPrice: string
  reinvestedShares: string
  holdingLotId?: string
  fundTxId: string
  note?: string
  createdAt: string
  updatedAt: string
}

export type AnalyticsRange = "1M" | "3M" | "6M" | "YTD" | "1Y" | "ALL"

export type BenchmarkId = "CSI300" | "CSIA500" | "SP500" | "NDX" | "HSI"

export const BENCHMARK_OPTIONS: ReadonlyArray<{
  id: BenchmarkId
  label: string
  shortLabel: string
}> = [
  { id: "CSI300", label: "沪深 300", shortLabel: "CSI 300" },
  { id: "CSIA500", label: "中证 A500", shortLabel: "CSI A500" },
  { id: "SP500", label: "标普 500", shortLabel: "S&P 500" },
  { id: "NDX", label: "纳斯达克 100", shortLabel: "NDX 100" },
  { id: "HSI", label: "恒生指数", shortLabel: "HSI" },
]

export interface AnalyticsSeriesPoint {
  timestamp: string
  date: string
  total: string
  principal: string
  profit: string
  nav: number
  twr: number
  drawdown: number
  benchmarkNav?: number
  benchmarkTwr?: number
  benchmarkDrawdown?: number
  assets?: Partial<Record<AssetId, string>>
  isLive: boolean
}

export interface AnalyticsBenchmark {
  id: BenchmarkId
  name: string
  symbol: string
  currency: string
  return: number | null
  annualizedReturn: number | null
  excessReturn: number | null
  alpha: number | null
  beta: number | null
  maxDrawdown: number | null
  volatility: number | null
  informationRatio: number | null
  error?: string
}

export interface AnalyticsMetrics {
  currentTotal: string
  currentPrincipal: string
  netProfit: string
  periodProfit: string
  simpleReturn: number | null
  twr: number | null
  annualizedReturn: number | null
  xirr: number | null
  maxDrawdown: number | null
  maxDrawdownPeakDate?: string
  maxDrawdownTroughDate?: string
  currentDrawdown: number | null
  volatility: number | null
  sharpeRatio: number | null
  sortinoRatio: number | null
  calmarRatio: number | null
  winRate: number | null
}

export interface PortfolioAnalytics {
  currency: string
  range: AnalyticsRange
  riskFreeRate: number
  pointCount: number
  snapshotCount: number
  spanDays: number
  series: AnalyticsSeriesPoint[]
  metrics: AnalyticsMetrics
  benchmark?: AnalyticsBenchmark
}

export interface Tag {
  id: string
  userId: string
  name: string
  groupName: string
  color: string
  sortOrder: number
  createdAt: string
  holdingCount?: number
}

export interface PortfolioTagTarget {
  portfolioId: string
  tagId: string
  userId: string
  targetPct: string
  updatedAt: string
}

export interface TagUntaggedSummary {
  value: string
  cost: string
  profit: string
  returnRate: number | null
  weight: number
  holdingCount: number
}

export interface TagSummaryItem extends TagUntaggedSummary {
  tag: Tag
}

export const TAG_COLOR_PRESETS = [
  "#4F46E5",
  "#0EA5E9",
  "#10B981",
  "#F59E0B",
  "#EF4444",
  "#EC4899",
  "#8B5CF6",
  "#14B8A6",
  "#F97316",
  "#6366F1",
  "#64748B",
  "#84CC16",
] as const

export const TAG_GROUP_PRESETS = ["地区", "行业", "策略", "风格"] as const
