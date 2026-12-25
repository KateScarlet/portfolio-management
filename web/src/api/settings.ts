import type { PortfolioCardLayoutItem } from "../lib/cardLayout"
import type { CSVImportResult, CsvExportType, RestoreMode, RestoreResult } from "../types"
import { downloadBlobResponse, request } from "./client"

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
  return request<CSVImportResult>(`/api/portfolios/${pid}/import/holdings/csv`, {
    method: "POST",
    body: JSON.stringify(payload),
  })
}
