import type {
  AnalyticsRange,
  BenchmarkId,
  Portfolio,
  PortfolioAnalytics,
  PortfolioRecord,
  PortfolioSummary,
  SnapshotStatus,
  SyncStatus,
} from "../types"
import { request } from "./client"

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

export async function fetchSummaryAnalytics(options?: {
  range?: AnalyticsRange
  currency?: string
  benchmark?: BenchmarkId
}): Promise<PortfolioAnalytics> {
  const params = new URLSearchParams()
  if (options?.range) params.set("range", options.range)
  if (options?.currency) params.set("currency", options.currency)
  if (options?.benchmark) params.set("benchmark", options.benchmark)
  const qs = params.toString()
  return request<PortfolioAnalytics>(`/api/summary/analytics${qs ? "?" + qs : ""}`)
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
  options?: { range?: AnalyticsRange; currency?: string; benchmark?: BenchmarkId }
): Promise<PortfolioAnalytics> {
  const params = new URLSearchParams()
  if (options?.range) params.set("range", options.range)
  if (options?.currency) params.set("currency", options.currency)
  if (options?.benchmark) params.set("benchmark", options.benchmark)
  const qs = params.toString()
  return request<PortfolioAnalytics>(`/api/portfolios/${pid}/analytics${qs ? "?" + qs : ""}`)
}

export async function triggerSync(pid: string): Promise<SyncStatus> {
  return request<SyncStatus>(`/api/portfolios/${pid}/sync/trigger`, { method: "POST" })
}
