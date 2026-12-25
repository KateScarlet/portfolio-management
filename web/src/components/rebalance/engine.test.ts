import { describe, expect, it } from "vite-plus/test"
import { MergedHolding } from "../../types"
import { computeRebalancePlan, formatRebalancePlanText } from "./engine"

const DEFAULT_TARGETS = {
  stocks: 25,
  bonds: 25,
  cash: 25,
  commodities: 25,
}

const SAMPLE_HOLDINGS: MergedHolding[] = [
  {
    id: "h-aapl",
    assetId: "stocks",
    symbol: "AAPL.US",
    name: "苹果",
    currency: "USD",
    shares: "10",
    price: "100",
    value: "1000", // 7000 CNY at 7
    cost: "800",
    accountId: "a1",
    accounts: [],
  },
  {
    id: "h-etf",
    assetId: "stocks",
    symbol: "510300",
    name: "沪深300ETF",
    currency: "CNY",
    shares: "700",
    price: "10",
    value: "7000",
    cost: "6500",
    accountId: "a1",
    accounts: [],
  },
  {
    id: "h-bond",
    assetId: "bonds",
    symbol: "TLT.US",
    name: "长期国债",
    currency: "USD",
    shares: "10",
    price: "100",
    value: "1000",
    cost: "1000",
    accountId: "a1",
    accounts: [],
  },
]

describe("rebalance engine", () => {
  it("preserves exact standard rebalancing behavior when extra cash is zero", () => {
    const plan = computeRebalancePlan({
      assets: { stocks: "4000", bonds: "2500", cash: "2500", commodities: "1000" },
      total: "10000",
      driftThreshold: 5,
      targetPcts: DEFAULT_TARGETS,
      mode: "standard",
      displayCurrency: "CNY",
    })

    const stocks = plan.items.find((i) => i.id === "stocks")!
    const commodities = plan.items.find((i) => i.id === "commodities")!
    const bonds = plan.items.find((i) => i.id === "bonds")!

    expect(stocks.action).toBe("sell")
    expect(stocks.suggestedDelta).toBe("-1500")
    expect(commodities.action).toBe("buy")
    expect(commodities.suggestedDelta).toBe("1500")
    expect(bonds.action).toBe("keep")
    expect(plan.maxDriftPct).toBeCloseTo(15, 5)
    expect(plan.projectedMaxDriftPct).toBeCloseTo(0, 5)
    expect(plan.totalBuy).toBe("1500")
    expect(plan.totalSell).toBe("1500")
  })

  it("solves buy-only water-filling optimality and conserves budget exactly", () => {
    // stocks 5000 (overweight), bonds 3000, cash 1000, commodities 1000; invested=10000
    // Full zero-sell cash needed = 5000 / 0.25 - 10000 = 10000
    const planPartial = computeRebalancePlan({
      assets: { stocks: "5000", bonds: "3000", cash: "1000", commodities: "1000" },
      total: "10000",
      driftThreshold: 5,
      targetPcts: DEFAULT_TARGETS,
      mode: "buy-only",
      cashAmount: "2000",
      displayCurrency: "CNY",
    })

    expect(planPartial.fullRebalanceCashNeeded).toBe("10000")
    expect(planPartial.totalSell).toBe("0")
    expect(Number(planPartial.totalBuy)).toBeCloseTo(2000, 4)

    const byId = Object.fromEntries(planPartial.items.map((i) => [i.id, i]))
    // With 2000 fresh cash, cash (1000) and commodities (1000) each get 1000 -> 2000 each
    expect(byId.stocks.action).toBe("keep")
    expect(byId.bonds.action).toBe("keep")
    expect(Number(byId.cash.suggestedDelta)).toBeCloseTo(1000, 4)
    expect(Number(byId.commodities.suggestedDelta)).toBeCloseTo(1000, 4)
    expect(planPartial.projectedMaxDriftPct).toBeLessThan(planPartial.maxDriftPct)

    // Full rebalance cash brings every category to exact target (5000 each -> total 20000)
    const planFull = computeRebalancePlan({
      assets: { stocks: "5000", bonds: "3000", cash: "1000", commodities: "1000" },
      total: "10000",
      driftThreshold: 5,
      targetPcts: DEFAULT_TARGETS,
      mode: "buy-only",
      cashAmount: "10000",
      displayCurrency: "CNY",
    })
    expect(planFull.projectedMaxDriftPct).toBeCloseTo(0, 5)
    expect(Number(planFull.totalBuy)).toBeCloseTo(10000, 4)
  })

  it("solves sell-only dual water-filling, selling zero-target assets first", () => {
    const plan = computeRebalancePlan({
      assets: { stocks: "6000", bonds: "2000", cash: "1000", commodities: "1000" },
      total: "10000",
      driftThreshold: 5,
      targetPcts: { stocks: 40, bonds: 40, cash: 20, commodities: 0 },
      mode: "sell-only",
      cashAmount: "2500",
      displayCurrency: "CNY",
    })

    const byId = Object.fromEntries(plan.items.map((i) => [i.id, i]))
    // First sell all 1000 commodities (0% target), then remaining 1500 comes from overweight stocks!
    expect(Number(byId.commodities.suggestedDelta)).toBeCloseTo(-1000, 4)
    expect(Number(byId.stocks.suggestedDelta)).toBeCloseTo(-1500, 4)
    expect(byId.bonds.action).toBe("keep")
    expect(byId.cash.action).toBe("keep")
    expect(plan.totalBuy).toBe("0")
    expect(Number(plan.totalSell)).toBeCloseTo(2500, 4)
    expect(plan.projectedTotal).toBe("7500")
  })

  it("clamps sell-only withdrawal at investedTotal", () => {
    const plan = computeRebalancePlan({
      assets: { stocks: "1000", bonds: "1000", cash: "0", commodities: "0" },
      total: "2500",
      driftThreshold: 5,
      targetPcts: { stocks: 50, bonds: 50, cash: 0, commodities: 0 },
      mode: "sell-only",
      cashAmount: "5000",
      displayCurrency: "CNY",
    })

    expect(plan.cashInput).toBe("2000")
    expect(plan.projectedTotal).toBe("0")
    expect(Number(plan.totalSell)).toBeCloseTo(2000, 4)
  })

  it("generates multi-currency per-holding breakdown with estimated shares and formats text", () => {
    const plan = computeRebalancePlan({
      assets: { stocks: "14000", bonds: "7000", cash: "0", commodities: "0" },
      total: "21000",
      driftThreshold: 5,
      targetPcts: { stocks: 50, bonds: 50, cash: 0, commodities: 0 },
      mode: "standard",
      holdings: SAMPLE_HOLDINGS,
      displayCurrency: "CNY",
      exchangeRates: { USD: "7" },
    })

    const stocks = plan.items.find((i) => i.id === "stocks")!
    // Must sell 3500 CNY of stocks split 50/50 between AAPL (7000 CNY) and 510300 (7000 CNY)
    expect(stocks.holdingSuggestions).toHaveLength(2)

    const aapl = stocks.holdingSuggestions.find((s) => s.symbol === "AAPL.US")!
    expect(Number(aapl.amountDisplay)).toBeCloseTo(1750, 4)
    expect(Number(aapl.amountNative)).toBeCloseTo(250, 4) // 1750 / 7 = 250 USD
    expect(Number(aapl.estimatedShares)).toBeCloseTo(2.5, 4) // 250 / 100 = 2.5 shares

    const etf = stocks.holdingSuggestions.find((s) => s.symbol === "510300")!
    expect(Number(etf.amountDisplay)).toBeCloseTo(1750, 4)
    expect(Number(etf.estimatedShares)).toBeCloseTo(175, 4)

    const text = formatRebalancePlanText(plan, "CNY")
    expect(text).toContain("再平衡方案（标准买卖）")
    expect(text).toContain("AAPL.US")
    expect(text).toContain("510300")
    expect(text).toContain("2.5")
  })

  it("supports extended asset classes (crypto and real_estate) in rebalancing", () => {
    const plan = computeRebalancePlan({
      assets: {
        stocks: "5000",
        bonds: "2000",
        cash: "1000",
        commodities: "0",
        crypto: "2000",
        real_estate: "0",
        other: "0",
      },
      total: "10000",
      driftThreshold: 5,
      targetPcts: {
        stocks: 50,
        bonds: 20,
        cash: 10,
        commodities: 0,
        crypto: 10,
        real_estate: 10,
        other: 0,
      },
      mode: "standard",
      displayCurrency: "CNY",
    })

    const byId = Object.fromEntries(plan.items.map((item) => [item.id, item]))
    expect(byId.crypto.action).toBe("sell")
    expect(Number(byId.crypto.suggestedDelta)).toBeCloseTo(-1000, 4)
    expect(byId.real_estate.action).toBe("buy")
    expect(Number(byId.real_estate.suggestedDelta)).toBeCloseTo(1000, 4)
    expect(byId.other.action).toBe("keep")

    const text = formatRebalancePlanText(plan, "CNY")
    expect(text).toContain("加密货币")
    expect(text).toContain("房地产/REITs")
    expect(text).not.toContain("其他")
  })
})
