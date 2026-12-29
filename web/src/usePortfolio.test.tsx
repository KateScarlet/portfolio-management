import { describe, it, expect, vi, beforeEach } from "vite-plus/test"
import { renderHook, act, waitFor } from "@testing-library/react"
import { usePortfolio } from "./usePortfolio"
import * as api from "./api"
import type { MergedHolding, PortfolioRecord } from "./types"

vi.mock("./api", () => ({
  fetchHoldings: vi.fn(),
  fetchRecords: vi.fn(),
  createHolding: vi.fn(),
  updateHolding: vi.fn(),
  deleteHolding: vi.fn(),
  createRecord: vi.fn(),
  deleteRecord: vi.fn(),
}))

const mockFetchHoldings = vi.mocked(api.fetchHoldings)
const mockFetchRecords = vi.mocked(api.fetchRecords)
const mockCreateRecord = vi.mocked(api.createRecord)

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason?: unknown) => void
  const promise = new Promise<T>((res, rej) => {
    resolve = res
    reject = rej
  })
  return { promise, resolve, reject }
}

function makeHolding(id: string, portfolioId: string, name: string): MergedHolding {
  return {
    id,
    portfolioId,
    accountId: "acc-1",
    assetId: "stocks",
    symbol: name,
    name,
    market: "US",
    currency: "USD",
    shares: "1",
    price: "100",
    costPrice: "100",
    value: "100",
    cost: "100",
    date: "2026-01-01T00:00:00Z",
    lots: [],
    accounts: [],
  }
}

function makeRecord(id: string, total: string): PortfolioRecord {
  return {
    id,
    timestamp: "2026-01-01T00:00:00Z",
    assets: { stocks: total },
    holdings: [],
    total,
    principal: total,
  }
}

describe("usePortfolio race guards", () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it("ignores stale refetchHoldings, refetchAll, and saveRecord responses after switching portfolios", async () => {
    const holdingA = makeHolding("h-a", "pf-a", "AAPL")
    const recordA = makeRecord("r-a", "100")
    const holdingB = makeHolding("h-b", "pf-b", "MSFT")
    const recordB = makeRecord("r-b", "200")

    mockFetchHoldings.mockImplementation(async (pid) => (pid === "pf-a" ? [holdingA] : [holdingB]))
    mockFetchRecords.mockImplementation(async (pid) => (pid === "pf-a" ? [recordA] : [recordB]))

    const { result, rerender } = renderHook(
      ({ portfolioId }) => usePortfolio(portfolioId, "USD", { USD: "1" }),
      { initialProps: { portfolioId: "pf-a" as string | null } }
    )

    await waitFor(() => {
      expect(result.current.holdings).toEqual([holdingA])
      expect(result.current.history).toEqual([recordA])
      expect(result.current.loading).toBe(false)
    })

    // Start slow mutations/refetches bound to portfolio A
    const staleHoldingsDef = deferred<MergedHolding[]>()
    const staleAllHoldingsDef = deferred<MergedHolding[]>()
    const staleAllRecordsDef = deferred<PortfolioRecord[]>()
    const staleCreateRecordDef = deferred<PortfolioRecord>()

    mockFetchHoldings
      .mockReturnValueOnce(staleHoldingsDef.promise)
      .mockReturnValueOnce(staleAllHoldingsDef.promise)
      .mockImplementation(async (pid) => (pid === "pf-b" ? [holdingB] : [holdingA]))
    mockFetchRecords
      .mockReturnValueOnce(staleAllRecordsDef.promise)
      .mockImplementation(async (pid) => (pid === "pf-b" ? [recordB] : [recordA]))
    mockCreateRecord.mockReturnValueOnce(staleCreateRecordDef.promise)

    let p1!: Promise<void>
    let p2!: Promise<void>
    let p3!: Promise<void>
    act(() => {
      p1 = result.current.refetchHoldings()
      p2 = result.current.refetchAll()
      p3 = result.current.saveRecord()
    })

    // Switch to portfolio B while portfolio A requests are still in flight
    rerender({ portfolioId: "pf-b" })
    expect(result.current.holdings).toEqual([])
    expect(result.current.history).toEqual([])
    expect(result.current.loading).toBe(true)

    await waitFor(() => {
      expect(result.current.holdings).toEqual([holdingB])
      expect(result.current.history).toEqual([recordB])
      expect(result.current.loading).toBe(false)
    })

    // Resolve all stale portfolio A requests and verify portfolio B stays intact
    await act(async () => {
      staleHoldingsDef.resolve([makeHolding("h-a-stale", "pf-a", "STALE1")])
      staleAllHoldingsDef.resolve([makeHolding("h-a-stale2", "pf-a", "STALE2")])
      staleAllRecordsDef.resolve([makeRecord("r-a-stale", "999")])
      staleCreateRecordDef.resolve(makeRecord("r-a-new", "888"))
      await Promise.all([p1, p2, p3])
    })

    expect(result.current.holdings).toEqual([holdingB])
    expect(result.current.history).toEqual([recordB])
  })
})
