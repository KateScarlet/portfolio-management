import type {
  PublicKeyCredentialCreationOptionsJSON,
  PublicKeyCredentialRequestOptionsJSON,
  RegistrationResponseJSON,
  AuthenticationResponseJSON,
} from "@simplewebauthn/browser"
import {
  Account,
  AccountManagementType,
  AccountProvider,
  AccountSyncMode,
  AccountSyncSummary,
  CSVImportResult,
  CsvExportType,
  Dividend,
  Holding,
  HoldingWithAccount,
  MergedHolding,
  MarketSourceConfig,
  Portfolio,
  PortfolioRecord,
  PortfolioSummary,
  RestoreMode,
  RestoreResult,
  SnapshotStatus,
  SourceTestComplete,
  SourceTestResult,
  SyncStatus,
  TestSourcesResult,
  UserInfo,
} from "./types"
import type { PortfolioCardLayoutItem } from "./lib/cardLayout"

const BASE = ""

async function request<T>(url: string, options?: RequestInit): Promise<T> {
  const res = await fetch(BASE + url, {
    headers: { "Content-Type": "application/json" },
    credentials: "include",
    ...options,
  })
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }))
    throw new Error(err.error || res.statusText)
  }
  if (res.status === 204) return undefined as T
  return res.json()
}

export async function fetchHoldings(pid: string, currency?: string): Promise<MergedHolding[]> {
  const params = new URLSearchParams()
  params.set("merge", "true")
  if (currency) params.set("currency", currency)
  return request<MergedHolding[]>(`/api/portfolios/${pid}/holdings?${params.toString()}`)
}

export async function createHolding(pid: string, h: Omit<Holding, "id">): Promise<Holding> {
  return request<Holding>(`/api/portfolios/${pid}/holdings`, {
    method: "POST",
    body: JSON.stringify(h),
  })
}

export async function updateHolding(
  pid: string,
  id: string,
  updates: Partial<Holding>
): Promise<Holding> {
  return request<Holding>(`/api/portfolios/${pid}/holdings/${id}`, {
    method: "PATCH",
    body: JSON.stringify(updates),
  })
}

export async function deleteHolding(pid: string, id: string): Promise<void> {
  await request<{ success: boolean }>(`/api/portfolios/${pid}/holdings/${id}`, {
    method: "DELETE",
  })
}

export async function deleteLot(pid: string, hid: string, lid: string): Promise<Holding> {
  return request<Holding>(`/api/portfolios/${pid}/holdings/${hid}/lots/${lid}`, {
    method: "DELETE",
  })
}

export async function updateLot(
  pid: string,
  hid: string,
  lid: string,
  data: Partial<import("./types").HoldingLot>
): Promise<Holding> {
  return request<Holding>(`/api/portfolios/${pid}/holdings/${hid}/lots/${lid}`, {
    method: "PATCH",
    body: JSON.stringify(data),
  })
}

export async function sellHolding(
  pid: string,
  id: string,
  shares: string,
  price: string,
  fee: string,
  value: string,
  date?: string
): Promise<{ soldHolding: Holding; availableFunds: string }> {
  return request<{ soldHolding: Holding; availableFunds: string }>(
    `/api/portfolios/${pid}/holdings/${id}/sell`,
    {
      method: "POST",
      body: JSON.stringify({ shares, price, fee, value, date }),
    }
  )
}

export async function fetchRecords(
  pid: string,
  options?: { limit?: number; offset?: number }
): Promise<PortfolioRecord[]> {
  const params = new URLSearchParams()
  if (options?.limit !== undefined) params.set("limit", String(options.limit))
  if (options?.offset !== undefined) params.set("offset", String(options.offset))
  const qs = params.toString()
  return request<PortfolioRecord[]>(`/api/portfolios/${pid}/records${qs ? "?" + qs : ""}`)
}

export async function createRecord(pid: string, currency?: string): Promise<PortfolioRecord> {
  const params = currency ? `?currency=${currency}` : ""
  return request<PortfolioRecord>(`/api/portfolios/${pid}/records${params}`, {
    method: "POST",
  })
}

export async function deleteRecord(pid: string, id: string): Promise<void> {
  await request<{ success: boolean }>(`/api/portfolios/${pid}/records/${id}`, {
    method: "DELETE",
  })
}

export async function fetchSnapshotStatus(pid: string): Promise<SnapshotStatus> {
  return request<SnapshotStatus>(`/api/portfolios/${pid}/snapshot/status`)
}

export async function fetchPortfolioAnalytics(
  pid: string,
  options?: { range?: import("./types").AnalyticsRange; currency?: string }
): Promise<import("./types").PortfolioAnalytics> {
  const params = new URLSearchParams()
  if (options?.range) params.set("range", options.range)
  if (options?.currency) params.set("currency", options.currency)
  const qs = params.toString()
  return request<import("./types").PortfolioAnalytics>(
    `/api/portfolios/${pid}/analytics${qs ? "?" + qs : ""}`
  )
}

export async function fetchSettings(pid: string): Promise<Record<string, string>> {
  return request<Record<string, string>>(`/api/portfolios/${pid}/settings`)
}

export async function updateSetting(
  pid: string,
  key: string,
  value: string
): Promise<{ key: string; value: string }> {
  return request<{ key: string; value: string }>(`/api/portfolios/${pid}/settings/${key}`, {
    method: "PUT",
    body: JSON.stringify({ value }),
  })
}

export async function updateSettings(
  pid: string,
  settings: Record<string, string>
): Promise<Record<string, string>> {
  return request<Record<string, string>>(`/api/portfolios/${pid}/settings`, {
    method: "PUT",
    body: JSON.stringify(settings),
  })
}

export async function fetchCardLayout(): Promise<{
  layout: PortfolioCardLayoutItem[]
  customized: boolean
}> {
  return request<{ layout: PortfolioCardLayoutItem[]; customized: boolean }>(
    "/api/settings/card-layout"
  )
}

export async function updateCardLayout(
  layout: PortfolioCardLayoutItem[]
): Promise<{ layout: PortfolioCardLayoutItem[]; customized: boolean }> {
  return request<{ layout: PortfolioCardLayoutItem[]; customized: boolean }>(
    "/api/settings/card-layout",
    {
      method: "PUT",
      body: JSON.stringify({ layout }),
    }
  )
}

export async function fetchAvailableFunds(
  pid: string
): Promise<{ currency: string; amount: string }[]> {
  return request<{ currency: string; amount: string }[]>(`/api/portfolios/${pid}/funds`)
}

export async function transferInFunds(
  pid: string,
  currency: string,
  amount: string,
  note: string
): Promise<{ status: string }> {
  return request<{ status: string }>(`/api/portfolios/${pid}/funds/transfer-in`, {
    method: "POST",
    body: JSON.stringify({ currency, amount, note }),
  })
}

export async function transferOutFunds(
  pid: string,
  currency: string,
  amount: string,
  note: string
): Promise<{ status: string }> {
  return request<{ status: string }>(`/api/portfolios/${pid}/funds/transfer-out`, {
    method: "POST",
    body: JSON.stringify({ currency, amount, note }),
  })
}

export async function transferBetweenFunds(
  pid: string,
  currency: string,
  amount: string,
  targetPortfolioId: string,
  note: string
): Promise<{ status: string }> {
  return request<{ status: string }>(`/api/portfolios/${pid}/funds/transfer`, {
    method: "POST",
    body: JSON.stringify({ currency, amount, targetPortfolioId, note }),
  })
}

export async function convertCurrency(
  pid: string,
  fromCurrency: string,
  toCurrency: string,
  fromAmount: string,
  toAmount: string,
  exchangeRate: string
): Promise<{ status: string }> {
  return request<{ status: string }>(`/api/portfolios/${pid}/funds/convert`, {
    method: "POST",
    body: JSON.stringify({ fromCurrency, toCurrency, fromAmount, toAmount, exchangeRate }),
  })
}

export async function fetchFundPrincipal(pid: string): Promise<import("./types").AvailableFund[]> {
  return request<import("./types").AvailableFund[]>(`/api/portfolios/${pid}/funds/principal`)
}

export async function fetchFundTransactions(
  pid: string,
  type?: string,
  options?: { limit?: number; offset?: number }
): Promise<import("./types").FundTransaction[]> {
  const params = new URLSearchParams()
  if (type) params.set("type", type)
  if (options?.limit !== undefined) params.set("limit", String(options.limit))
  if (options?.offset !== undefined) params.set("offset", String(options.offset))
  const qs = params.toString()
  return request<import("./types").FundTransaction[]>(
    `/api/portfolios/${pid}/fund-transactions${qs ? "?" + qs : ""}`
  )
}

export async function triggerSync(pid: string): Promise<SyncStatus> {
  return request<SyncStatus>(`/api/portfolios/${pid}/sync/trigger`, { method: "POST" })
}

export async function fetchPrice(
  symbol: string,
  market?: string
): Promise<{
  symbol: string
  name: string
  price: number
  originalPrice: number
  currency: string
  originalCurrency: string
  unit: string
}> {
  const params = market ? `?market=${market}` : ""
  return request(`/api/price/${encodeURIComponent(symbol)}${params}`)
}

export async function fetchExchangeRate(pair: string): Promise<{ rate: string }> {
  return request(`/api/exchange/${encodeURIComponent(pair)}`)
}

export async function fetchPortfolios(): Promise<Portfolio[]> {
  return request<Portfolio[]>("/api/portfolios")
}

export async function createPortfolio(name: string, description?: string): Promise<Portfolio> {
  return request<Portfolio>("/api/portfolios", {
    method: "POST",
    body: JSON.stringify({ name, description }),
  })
}

export async function updatePortfolio(
  id: string,
  updates: { name?: string; description?: string }
): Promise<Portfolio> {
  return request<Portfolio>(`/api/portfolios/${id}`, {
    method: "PATCH",
    body: JSON.stringify(updates),
  })
}

export async function deletePortfolio(id: string): Promise<void> {
  await request<{ success: boolean }>(`/api/portfolios/${id}`, {
    method: "DELETE",
  })
}

export async function fetchSummary(currency?: string): Promise<PortfolioSummary> {
  const params = currency ? `?currency=${encodeURIComponent(currency)}` : ""
  return request<PortfolioSummary>(`/api/summary${params}`)
}

export async function testTelegramConnection(
  botToken: string,
  chatID: string
): Promise<{ success: boolean; botName?: string; error?: string }> {
  return request<{ success: boolean; botName?: string; error?: string }>("/api/telegram/test", {
    method: "POST",
    body: JSON.stringify({ botToken, chatID, type: "connection" }),
  })
}

export async function testTelegramMessage(
  botToken: string,
  chatID: string,
  type: "price" | "drift" | "summary",
  portfolioId: string
): Promise<{ success: boolean; error?: string }> {
  return request<{ success: boolean; error?: string }>("/api/telegram/test", {
    method: "POST",
    body: JSON.stringify({ botToken, chatID, type, portfolioId }),
  })
}

export async function testBarkConnection(
  deviceKey: string,
  serverURL: string
): Promise<{ success: boolean; error?: string }> {
  return request<{ success: boolean; error?: string }>("/api/bark/test", {
    method: "POST",
    body: JSON.stringify({ deviceKey, serverURL, type: "connection" }),
  })
}

export async function testBarkMessage(
  deviceKey: string,
  serverURL: string,
  type: "price" | "drift" | "summary",
  portfolioId: string
): Promise<{ success: boolean; error?: string }> {
  return request<{ success: boolean; error?: string }>("/api/bark/test", {
    method: "POST",
    body: JSON.stringify({ deviceKey, serverURL, type, portfolioId }),
  })
}

export async function fetchSetupStatus(): Promise<{ configured: boolean }> {
  return request<{ configured: boolean }>("/api/setup/status")
}

export async function submitSetup(config: {
  databaseType: string
  databaseHost: string
  databasePort: string
  databaseName: string
  databaseUsername: string
  databasePassword: string
  databaseSslMode: string
  username: string
  password: string
}): Promise<{ success: boolean }> {
  return request<{ success: boolean }>("/api/setup/complete", {
    method: "POST",
    body: JSON.stringify(config),
  })
}

export async function login(username: string, password: string): Promise<{ user: UserInfo }> {
  return request<{ user: UserInfo }>("/api/auth/login", {
    method: "POST",
    body: JSON.stringify({ username, password }),
  })
}

export async function logout(): Promise<void> {
  await request<{ success: boolean }>("/api/auth/logout", { method: "POST" })
}

export async function fetchMe(): Promise<UserInfo> {
  return request<UserInfo>("/api/auth/me")
}

export async function register(
  username: string,
  password: string,
  role: string
): Promise<UserInfo> {
  return request<UserInfo>("/api/users", {
    method: "POST",
    body: JSON.stringify({ username, password, role }),
  })
}

export async function listUsers(): Promise<UserInfo[]> {
  return request<UserInfo[]>("/api/users")
}

export async function deleteUser(id: string): Promise<void> {
  await request<{ success: boolean }>(`/api/users/${id}`, { method: "DELETE" })
}

export interface OIDCConfig {
  enabled: boolean
  issuer: string
  clientID: string
  clientSecret: string
  redirectURL: string
}

export async function fetchOIDCConfig(): Promise<OIDCConfig> {
  return request<OIDCConfig>("/api/oidc/config")
}

export async function updateOIDCConfig(config: OIDCConfig): Promise<OIDCConfig> {
  return request<OIDCConfig>("/api/oidc/config", {
    method: "PUT",
    body: JSON.stringify(config),
  })
}

export interface WebAuthnConfig {
  enabled: boolean
  rpid: string
  rpOrigins: string[]
}

export async function fetchWebAuthnConfig(): Promise<WebAuthnConfig> {
  return request<WebAuthnConfig>("/api/oidc/webauthn-config")
}

export async function updateWebAuthnConfig(config: WebAuthnConfig): Promise<WebAuthnConfig> {
  return request<WebAuthnConfig>("/api/oidc/webauthn-config", {
    method: "PUT",
    body: JSON.stringify(config),
  })
}

export interface WebAuthnCredentialInfo {
  id: string
  name: string
  createdAt: string | number
  lastUsedAt: string | number | null
}

export async function webAuthnRegisterStart(
  name: string
): Promise<PublicKeyCredentialCreationOptionsJSON> {
  return request("/api/webauthn/register/start", {
    method: "POST",
    body: JSON.stringify({ name }),
  })
}

export async function webAuthnRegisterFinish(
  data: RegistrationResponseJSON
): Promise<{ success: string }> {
  return request("/api/webauthn/register/finish", {
    method: "POST",
    body: JSON.stringify(data),
  })
}

export async function webAuthnLoginStart(): Promise<PublicKeyCredentialRequestOptionsJSON> {
  return request("/api/webauthn/login/start", { method: "POST" })
}

export async function webAuthnLoginFinish(
  data: AuthenticationResponseJSON
): Promise<{ user: UserInfo }> {
  return request<{ user: UserInfo }>("/api/webauthn/login/finish", {
    method: "POST",
    body: JSON.stringify(data),
  })
}

export async function webAuthnListCredentials(): Promise<WebAuthnCredentialInfo[]> {
  return request<WebAuthnCredentialInfo[]>("/api/webauthn/credentials")
}

export async function webAuthnDeleteCredential(id: string): Promise<void> {
  await request<{ success: boolean }>(`/api/webauthn/credentials/${id}`, { method: "DELETE" })
}

// Account API
export interface AccountSyncConfigPayload {
  provider?: string
  targetPortfolioId?: string
  credentials?: Record<string, string>
  syncMode?: AccountSyncMode
  syncIntervalMinutes?: number
  enabled?: boolean
}

export async function fetchAccountProviders(): Promise<AccountProvider[]> {
  return request<AccountProvider[]>("/api/account-providers")
}

export async function testProviderCredentials(data: {
  provider: string
  credentials: Record<string, string>
}): Promise<{ success: boolean; message: string; credentials?: Record<string, string> }> {
  return request<{ success: boolean; message: string; credentials?: Record<string, string> }>(
    "/api/account-providers/test",
    {
      method: "POST",
      body: JSON.stringify(data),
    }
  )
}

export async function fetchAccounts(): Promise<Account[]> {
  return request<Account[]>("/api/accounts")
}

export async function createAccount(data: {
  name: string
  description?: string
  broker?: string
  managementType?: AccountManagementType
  syncConfig?: AccountSyncConfigPayload
}): Promise<Account> {
  return request<Account>("/api/accounts", {
    method: "POST",
    body: JSON.stringify(data),
  })
}

export async function updateAccount(
  id: string,
  updates: {
    name?: string
    description?: string
    broker?: string
    syncConfig?: AccountSyncConfigPayload
  }
): Promise<Account> {
  return request<Account>(`/api/accounts/${id}`, {
    method: "PATCH",
    body: JSON.stringify(updates),
  })
}

export async function deleteAccount(id: string): Promise<void> {
  await request<{ success: boolean }>(`/api/accounts/${id}`, {
    method: "DELETE",
  })
}

export async function testAccountSync(id: string): Promise<{ success: boolean; message: string }> {
  return request<{ success: boolean; message: string }>(`/api/accounts/${id}/sync/test`, {
    method: "POST",
  })
}

export async function buildProviderOAuthURL(data: {
  provider: string
  accountId?: string
  credentials?: Record<string, string>
}): Promise<{ authUrl: string; sessionId?: string; oauthFlow?: "callback" | "scan" }> {
  return request<{ authUrl: string; sessionId?: string; oauthFlow?: "callback" | "scan" }>(
    "/api/account-providers/oauth/url",
    {
      method: "POST",
      body: JSON.stringify(data),
    }
  )
}

export async function exchangeProviderOAuthCode(data: {
  provider: string
  accountId?: string
  credentials?: Record<string, string>
  callbackUrl: string
  sessionId?: string
}): Promise<{
  success: boolean
  message: string
  credentials?: Record<string, string>
  syncConfig?: AccountSyncSummary
}> {
  return request("/api/account-providers/oauth/exchange", {
    method: "POST",
    body: JSON.stringify(data),
  })
}

export async function triggerAccountSync(id: string): Promise<{
  success: boolean
  result: {
    created: number
    updated: number
    cleared: number
    tradesAdded?: number
    dividendsAdded?: number
    partial?: boolean
    warnings?: string[]
  }
  syncConfig?: AccountSyncSummary
}> {
  return request(`/api/accounts/${id}/sync`, {
    method: "POST",
  })
}

export async function convertAccountToManual(id: string): Promise<Account> {
  return request<Account>(`/api/accounts/${id}/convert-to-manual`, {
    method: "POST",
  })
}

export async function fetchAccountViewHoldings(
  currency?: string,
  accountId?: string
): Promise<HoldingWithAccount[]> {
  const params = new URLSearchParams()
  if (currency) params.set("currency", currency)
  if (accountId) params.set("account_id", accountId)
  const qs = params.toString()
  return request<HoldingWithAccount[]>(`/api/accounts/all-holdings${qs ? "?" + qs : ""}`)
}

export async function fetchMarketSources(): Promise<MarketSourceConfig> {
  return request<MarketSourceConfig>("/api/settings/market-sources")
}

export async function updateMarketSources(
  config: Record<string, string[]>
): Promise<{ status: string }> {
  return request<{ status: string }>("/api/settings/market-sources", {
    method: "PUT",
    body: JSON.stringify(config),
  })
}

export async function testMarketSources(
  config: Record<string, string[]>
): Promise<TestSourcesResult> {
  return request<TestSourcesResult>("/api/settings/market-sources/test", {
    method: "POST",
    body: JSON.stringify(config),
  })
}

export interface SourceTestStreamOptions {
  onResult: (key: string, source: string, market: string, result: SourceTestResult) => void
  onComplete: (summary: SourceTestComplete) => void
  onError: (error: Error) => void
}

export async function testMarketSourcesStream(
  config: Record<string, string[]>,
  options: SourceTestStreamOptions
): Promise<void> {
  try {
    const res = await fetch(BASE + "/api/settings/market-sources/test", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      credentials: "include",
      body: JSON.stringify(config),
    })

    if (!res.ok) {
      const err = await res.json().catch(() => ({ error: res.statusText }))
      options.onError(new Error(err.error || res.statusText))
      return
    }

    if (!res.body) {
      options.onError(new Error("响应流不可用"))
      return
    }

    const reader = res.body.getReader()
    const decoder = new TextDecoder()
    let buffer = ""
    let eventType = ""
    let completed = false
    let totalCount = 0
    let successCount = 0
    let failCount = 0

    const processLines = (lines: string[]) => {
      for (const rawLine of lines) {
        const line = rawLine.replace(/\r$/, "")
        if (line === "") {
          eventType = ""
        } else if (line.startsWith("event:")) {
          eventType = line.slice(6).trim()
        } else if (line.startsWith("data:")) {
          const data = line.slice(5).trim()
          try {
            const parsed = JSON.parse(data)
            if (eventType === "source-test-result") {
              totalCount += 1
              if (parsed.result?.success) {
                successCount += 1
              } else {
                failCount += 1
              }
              options.onResult(parsed.key, parsed.source, parsed.market, parsed.result)
            } else if (eventType === "source-test-complete") {
              completed = true
              options.onComplete(parsed)
            }
          } catch {
            // skip malformed data
          }
        }
      }
    }

    while (true) {
      const { done, value } = await reader.read()
      if (done) break

      buffer += decoder.decode(value, { stream: true })
      const lines = buffer.split("\n")
      buffer = lines.pop() || ""
      processLines(lines)
    }

    buffer += decoder.decode()
    if (buffer.length > 0) {
      processLines(buffer.split("\n"))
    }
    if (!completed) {
      options.onComplete({ total: totalCount, success: successCount, failed: failCount })
    }
  } catch (err) {
    options.onError(err instanceof Error ? err : new Error(String(err)))
  }
}

// Dividend API
export async function recordDividend(
  pid: string,
  data: {
    holdingId: string
    grossAmount: string
    taxAmount: string
    type: "cash" | "reinvest"
    paymentDate: string
    reinvestmentPrice: string
    note?: string
  }
): Promise<Dividend> {
  return request<Dividend>(`/api/portfolios/${pid}/dividends`, {
    method: "POST",
    body: JSON.stringify(data),
  })
}

export async function fetchDividends(pid: string, holdingId?: string): Promise<Dividend[]> {
  const params = holdingId ? `?holdingId=${holdingId}` : ""
  return request<Dividend[]>(`/api/portfolios/${pid}/dividends${params}`)
}

export async function deleteDividend(pid: string, id: string): Promise<void> {
  await request<void>(`/api/portfolios/${pid}/dividends/${id}`, {
    method: "DELETE",
  })
}

export async function updateDividend(
  pid: string,
  id: string,
  data: {
    grossAmount: string
    taxAmount: string
    type: "cash" | "reinvest"
    paymentDate: string
    reinvestmentPrice: string
    note?: string
  }
): Promise<Dividend> {
  return request<Dividend>(`/api/portfolios/${pid}/dividends/${id}`, {
    method: "PATCH",
    body: JSON.stringify(data),
  })
}

async function downloadBlobResponse(url: string, fallbackFilename: string): Promise<void> {
  const res = await fetch(BASE + url, {
    credentials: "include",
  })
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }))
    throw new Error(err.error || res.statusText)
  }
  const cd = res.headers.get("Content-Disposition") || ""
  const match = cd.match(/filename\*?=(?:UTF-8''|")?([^";]+)/i)
  const filename = match ? decodeURIComponent(match[1].replace(/"/g, "").trim()) : fallbackFilename

  const blob = await res.blob()
  const objectUrl = URL.createObjectURL(blob)
  const a = document.createElement("a")
  a.href = objectUrl
  a.download = filename
  document.body.appendChild(a)
  a.click()
  a.remove()
  URL.revokeObjectURL(objectUrl)
}

export async function downloadBackup(includeSecrets = false): Promise<void> {
  const qs = includeSecrets ? "?includeSecrets=true" : ""
  await downloadBlobResponse(`/api/backup/export${qs}`, "portfolio-backup.json")
}

export async function restoreBackup(payload: {
  mode: RestoreMode
  dryRun?: boolean
  backup: unknown
}): Promise<RestoreResult> {
  return request<RestoreResult>("/api/backup/restore", {
    method: "POST",
    body: JSON.stringify(payload),
  })
}

export async function downloadPortfolioCSV(pid: string, type: CsvExportType): Promise<void> {
  await downloadBlobResponse(
    `/api/portfolios/${pid}/export/csv?type=${encodeURIComponent(type)}`,
    `${type}.csv`
  )
}

export async function downloadHoldingsCSVTemplate(pid: string): Promise<void> {
  await downloadBlobResponse(
    `/api/portfolios/${pid}/import/holdings/template`,
    "holdings-template.csv"
  )
}

export async function importHoldingsCSV(
  pid: string,
  payload: { csv: string; dryRun?: boolean; autoCreateAccounts?: boolean }
): Promise<CSVImportResult> {
  const res = await fetch(`${BASE}/api/portfolios/${pid}/import/holdings/csv`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    credentials: "include",
    body: JSON.stringify(payload),
  })
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }))
    throw new Error(err.error || res.statusText)
  }
  return res.json()
}
