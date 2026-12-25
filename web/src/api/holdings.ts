import type { Dividend, Holding, HoldingLot, MergedHolding } from "../types"
import { request } from "./client"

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
  data: Partial<HoldingLot>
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
