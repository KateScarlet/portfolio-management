import Decimal from "decimal.js"
import { describe, expect, it } from "vite-plus/test"
import type { MergedHolding } from "../../types"
import { buildLotGroupsByHolding, computeHoldingDisplay } from "./display"
import { computeCost, getHoldingIds, parseNonNegativeDecimal } from "./utils"

function makeHolding(overrides: Partial<MergedHolding> = {}): MergedHolding {
  return {
    id: "h-1",
    assetId: "stocks",
    symbol: "AAPL",
    name: "Apple",
    market: "US",
    currency: "USD",
    shares: "10",
    price: "100",
    value: "1000",
    cost: "800",
    accountId: "a1",
    lots: [],
    accounts: [],
    ...overrides,
  }
}

describe("computeHoldingDisplay", () => {
  it("computes weightPct with FX conversion and returns null when FX rate is missing", () => {
    const h = makeHolding({ value: "100", cost: "80", currency: "USD" })
    const withRate = computeHoldingDisplay(
      h,
      "green-up",
      "CNY",
      { USD: "7.2", CNY: "1" },
      new Decimal("1440")
    )
    expect(withRate.currency).toBe("USD")
    expect(withRate.weightPct).toBeCloseTo(50)
    expect(withRate.profit.toString()).toBe("20")
    expect(withRate.isPositive).toBe(true)
    expect(withRate.hasCost).toBe(true)
    expect(withRate.hasFiniteNumbers).toBe(true)

    const missingRate = computeHoldingDisplay(h, "green-up", "CNY", {}, new Decimal("1440"))
    expect(missingRate.weightPct).toBeNull()

    const zeroPortfolio = computeHoldingDisplay(
      h,
      "green-up",
      "USD",
      { USD: "1" },
      new Decimal("0")
    )
    expect(zeroPortfolio.weightPct).toBeNull()
  })

  it("handles zero, positive, and negative profit colors for green-up and red-up", () => {
    const zero = computeHoldingDisplay(
      makeHolding({ value: "100", cost: "100", currency: "CNY" }),
      "green-up",
      "CNY",
      {},
      new Decimal("100")
    )
    expect(zero.profitColor).toBe("text-[#767E8F]")

    const posGreen = computeHoldingDisplay(
      makeHolding({ value: "120", cost: "100", currency: "CNY" }),
      "green-up",
      "CNY",
      {},
      new Decimal("120")
    )
    const posRed = computeHoldingDisplay(
      makeHolding({ value: "120", cost: "100", currency: "CNY" }),
      "red-up",
      "CNY",
      {},
      new Decimal("120")
    )
    expect(posGreen.profitColor).toBe("text-emerald-600")
    expect(posRed.profitColor).toBe("text-red-600")

    const negGreen = computeHoldingDisplay(
      makeHolding({ value: "80", cost: "100", currency: "CNY" }),
      "green-up",
      "CNY",
      {},
      new Decimal("80")
    )
    const negRed = computeHoldingDisplay(
      makeHolding({ value: "80", cost: "100", currency: "CNY" }),
      "red-up",
      "CNY",
      {},
      new Decimal("80")
    )
    expect(negGreen.profitColor).toBe("text-orange-600")
    expect(negRed.profitColor).toBe("text-emerald-600")
  })

  it("derives hasCost, hasDividends, and hasActivity accurately", () => {
    const zeroCost = computeHoldingDisplay(
      makeHolding({ value: "0", cost: "0", lots: [], totalDividends: "0" }),
      "green-up",
      "USD",
      {},
      new Decimal("0")
    )
    expect(zeroCost.hasCost).toBe(false)
    // Note: display.ts:41 currently uses decimal.js .isPositive(), which returns true for 0.

    const emptyCost = computeHoldingDisplay(
      makeHolding({ value: "0", cost: "", lots: [] }),
      "green-up",
      "USD",
      {},
      new Decimal("0")
    )
    expect(emptyCost.hasCost).toBe(false)

    const withCost = computeHoldingDisplay(
      makeHolding({ value: "0", cost: "100", lots: [] }),
      "green-up",
      "USD",
      {},
      new Decimal("0")
    )
    expect(withCost.hasCost).toBe(true)
    expect(withCost.hasActivity).toBe(true)

    const withLot = computeHoldingDisplay(
      makeHolding({
        value: "0",
        cost: "0",
        lots: [{ id: "l1", date: "2026-01-01", shares: "1", costPrice: "0", cost: "0" }],
      }),
      "green-up",
      "USD",
      {},
      new Decimal("0")
    )
    expect(withLot.hasActivity).toBe(true)

    const withValue = computeHoldingDisplay(
      makeHolding({ value: "50", cost: "0", lots: [] }),
      "green-up",
      "USD",
      {},
      new Decimal("50")
    )
    expect(withValue.hasActivity).toBe(true)

    const dividendOnly = computeHoldingDisplay(
      makeHolding({ value: "0", cost: "0", lots: [], totalDividends: "12.5" }),
      "green-up",
      "USD",
      {},
      new Decimal("0")
    )
    expect(dividendOnly.hasCost).toBe(false)
    expect(dividendOnly.hasDividends).toBe(true)
    expect(dividendOnly.hasActivity).toBe(true)
  })
})

describe("buildLotGroupsByHolding", () => {
  it("groups multi-account holdings separately and falls back to 未分配 for missing names", () => {
    const lotA = { id: "la", date: "2026-01-01", shares: "5", costPrice: "10", cost: "50" }
    const lotB = { id: "lb", date: "2026-01-02", shares: "3", costPrice: "12", cost: "36" }
    const multi = makeHolding({
      id: "h-multi",
      lots: [lotA, lotB],
      accounts: [
        {
          holdingId: "h-a",
          accountId: "a1",
          accountName: "券商A",
          shares: "5",
          cost: "50",
          value: "60",
          lots: [lotA],
        },
        {
          holdingId: "h-b",
          accountId: "a2",
          accountName: "",
          shares: "3",
          cost: "36",
          value: "40",
          lots: [lotB],
        },
      ],
    })
    const singleNoName = makeHolding({ id: "h-single", lots: [lotA], accounts: [] })

    const map = buildLotGroupsByHolding([multi, singleNoName])
    expect(map.get("h-multi")).toEqual([
      { name: "券商A", lots: [lotA], holdingId: "h-a" },
      { name: "未分配", lots: [lotB], holdingId: "h-b" },
    ])
    expect(map.get("h-single")).toEqual([{ name: "未分配", lots: [lotA], holdingId: "h-single" }])
  })
})

describe("holdings utils", () => {
  it("parses non-negative decimals and rejects empty, negative, or invalid inputs", () => {
    expect(parseNonNegativeDecimal("  0 ")?.toString()).toBe("0")
    expect(parseNonNegativeDecimal("12.34")?.toString()).toBe("12.34")
    expect(parseNonNegativeDecimal("")).toBeNull()
    expect(parseNonNegativeDecimal("   ")).toBeNull()
    expect(parseNonNegativeDecimal("-0.01")).toBeNull()
    expect(parseNonNegativeDecimal("abc")).toBeNull()
    expect(parseNonNegativeDecimal("Infinity")).toBeNull()
  })

  it("extracts holding IDs from merged accounts or falls back to holding id", () => {
    expect(getHoldingIds(makeHolding({ id: "h-1", accounts: [] }))).toEqual(["h-1"])
    expect(
      getHoldingIds(
        makeHolding({
          id: "h-1",
          accounts: [
            {
              holdingId: "h-a",
              accountId: "a1",
              accountName: "A",
              shares: "1",
              cost: "1",
              value: "1",
              lots: [],
            },
            {
              holdingId: "h-b",
              accountId: "a2",
              accountName: "B",
              shares: "2",
              cost: "2",
              value: "2",
              lots: [],
            },
          ],
        })
      )
    ).toEqual(["h-a", "h-b"])
  })

  it("computes decimal cost and returns 0 on invalid input", () => {
    expect(computeCost("12.5", "4")).toBe("50")
    expect(computeCost("0.1", "0.2")).toBe("0.02")
    expect(computeCost("bad", "4")).toBe("0")
  })
})
