import type {
  Account,
  AccountManagementType,
  AccountProvider,
  AccountSyncMode,
  AccountSyncSummary,
  Holding,
  HoldingWithAccount,
} from "../types"
import { request } from "./client"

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
  accountId?: string,
  includeHidden?: boolean
): Promise<HoldingWithAccount[]> {
  const params = new URLSearchParams()
  if (currency) params.set("currency", currency)
  if (accountId) params.set("account_id", accountId)
  if (includeHidden) params.set("include_hidden", "true")
  const qs = params.toString()
  return request<HoldingWithAccount[]>(`/api/accounts/all-holdings${qs ? "?" + qs : ""}`)
}

export async function fetchAccountHoldings(
  accountId: string,
  options?: { currency?: string; includeHidden?: boolean }
): Promise<Holding[]> {
  const params = new URLSearchParams()
  if (options?.currency) params.set("currency", options.currency)
  if (options?.includeHidden) params.set("include_hidden", "true")
  const qs = params.toString()
  return request<Holding[]>(`/api/accounts/${accountId}/holdings${qs ? "?" + qs : ""}`)
}
