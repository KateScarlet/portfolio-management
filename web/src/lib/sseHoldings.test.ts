import { describe, expect, it } from "vite-plus/test"
import type { MergedHolding } from "../types"
import { applyPriceUpdatesToHoldings } from "./sseHoldings"

describe("applyPriceUpdatesToHoldings", () => {
  it("updates single-account holding matched by holdingId and leaves unmatched references unchanged", () => {
    const h1: MergedHolding = {
      id: "h-1",
      assetId: "stocks",
      symbol: "AAPL.US",
      market: "US",
      currency: "USD",
      shares: "10",
      price: "100",
      value: "1000",
      cost: "900",
      accountId: "acc-1",
      accounts: [],
    }
    const h2: MergedHolding = {
      id: "h-2",
      assetId: "bonds",
      symbol: "TLT.US",
      market: "US",
      currency: "USD",
      shares: "5",
      price: "90",
      value: "450",
      cost: "440",
      accountId: "acc-1",
      accounts: [],
    }

    const next = applyPriceUpdatesToHoldings(
      [h1, h2],
      [{ holdingId: "h-1", symbol: "AAPL.US", price: "120", value: "1200" }]
    )

    expect(next[0].price).toBe("120")
    expect(next[0].value).toBe("1200")
    expect(next[1]).toBe(h2)
  })

  it("matches single-account holding by symbol, market, and currency when holdingId differs", () => {
    const h: MergedHolding = {
      id: "h-local",
      assetId: "stocks",
      symbol: "0700.HK",
      market: "HK",
      currency: "HKD",
      shares: "100",
      price: "300",
      value: "30000",
      cost: "28000",
      accountId: "acc-1",
      accounts: [],
    }

    const wrongMarket = applyPriceUpdatesToHoldings(
      [h],
      [{ symbol: "0700.HK", market: "US", currency: "HKD", price: "999", value: "99900" }]
    )
    expect(wrongMarket[0]).toBe(h)

    const rightMatch = applyPriceUpdatesToHoldings(
      [h],
      [{ symbol: "0700.HK", market: "HK", currency: "HKD", price: "320", value: "32000" }]
    )
    expect(rightMatch[0].price).toBe("320")
    expect(rightMatch[0].value).toBe("32000")
  })

  it("recalculates merged value across multi-account holdings", () => {
    const merged: MergedHolding = {
      id: "h-1",
      assetId: "stocks",
      symbol: "510300",
      market: "CN",
      currency: "CNY",
      shares: "300",
      price: "4",
      value: "1200",
      cost: "1000",
      accountId: "acc-1",
      accounts: [
        {
          holdingId: "h-1",
          accountId: "acc-1",
          accountName: "券商A",
          shares: "100",
          cost: "350",
          value: "400",
        },
        {
          holdingId: "h-2",
          accountId: "acc-2",
          accountName: "券商B",
          shares: "200",
          cost: "650",
          value: "800",
        },
      ],
    }

    const next = applyPriceUpdatesToHoldings(
      [merged],
      [
        { holdingId: "h-1", symbol: "510300", price: "4.5", value: "450" },
        { holdingId: "h-2", symbol: "510300", price: "4.5", value: "900" },
      ]
    )

    expect(next[0].price).toBe("4.5")
    expect(next[0].value).toBe("1350")
    expect(next[0].accounts[0].value).toBe("450")
    expect(next[0].accounts[1].value).toBe("900")
  })
})
