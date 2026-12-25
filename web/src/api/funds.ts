import type { AvailableFund, FundTransaction } from "../types"
import { request } from "./client"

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

export async function fetchFundPrincipal(pid: string): Promise<AvailableFund[]> {
  return request<AvailableFund[]>(`/api/portfolios/${pid}/funds/principal`)
}

export async function fetchFundTransactions(
  pid: string,
  type?: string,
  options?: { limit?: number; offset?: number }
): Promise<FundTransaction[]> {
  const params = new URLSearchParams()
  if (type) params.set("type", type)
  if (options?.limit !== undefined) params.set("limit", String(options.limit))
  if (options?.offset !== undefined) params.set("offset", String(options.offset))
  const qs = params.toString()
  return request<FundTransaction[]>(`/api/portfolios/${pid}/fund-transactions${qs ? "?" + qs : ""}`)
}
