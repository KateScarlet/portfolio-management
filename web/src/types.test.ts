import { describe, it, expect } from "vite-plus/test"
import {
  AssetId,
  ASSET_DEFINITIONS,
  BENCHMARK_OPTIONS,
  COMMODITY_SYMBOLS,
  CRYPTO_SYMBOLS,
  MARKET_OPTIONS,
} from "./types"

describe("ASSET_DEFINITIONS", () => {
  it("has all seven asset types", () => {
    expect(ASSET_DEFINITIONS.stocks).toBeDefined()
    expect(ASSET_DEFINITIONS.bonds).toBeDefined()
    expect(ASSET_DEFINITIONS.cash).toBeDefined()
    expect(ASSET_DEFINITIONS.commodities).toBeDefined()
    expect(ASSET_DEFINITIONS.crypto).toBeDefined()
    expect(ASSET_DEFINITIONS.real_estate).toBeDefined()
    expect(ASSET_DEFINITIONS.other).toBeDefined()
  })

  it("each asset has required fields", () => {
    const coreIds: AssetId[] = ["stocks", "bonds", "cash", "commodities"]
    const extraIds: AssetId[] = ["crypto", "real_estate", "other"]
    for (const id of coreIds) {
      const def = ASSET_DEFINITIONS[id]
      expect(def.id).toBe(id)
      expect(def.name).toBeTruthy()
      expect(def.description).toBeTruthy()
      expect(def.color).toBeTruthy()
      expect(def.targetPct).toBe(25)
    }
    for (const id of extraIds) {
      const def = ASSET_DEFINITIONS[id]
      expect(def.id).toBe(id)
      expect(def.name).toBeTruthy()
      expect(def.description).toBeTruthy()
      expect(def.color).toBeTruthy()
      expect(def.targetPct).toBe(0)
    }
  })

  it("target percentages sum to 100", () => {
    const total = Object.values(ASSET_DEFINITIONS).reduce((sum, d) => sum + d.targetPct, 0)
    expect(total).toBe(100)
  })
})

describe("COMMODITY_SYMBOLS", () => {
  it("has entries", () => {
    expect(COMMODITY_SYMBOLS.length).toBeGreaterThan(0)
  })

  it("each has symbol and name", () => {
    for (const c of COMMODITY_SYMBOLS) {
      expect(c.symbol).toBeTruthy()
      expect(c.name).toBeTruthy()
    }
  })
})

describe("CRYPTO_SYMBOLS", () => {
  it("has entries", () => {
    expect(CRYPTO_SYMBOLS.length).toBeGreaterThan(0)
  })

  it("each has symbol and name", () => {
    for (const c of CRYPTO_SYMBOLS) {
      expect(c.symbol).toBeTruthy()
      expect(c.name).toBeTruthy()
    }
  })
})

describe("MARKET_OPTIONS", () => {
  it("includes all required markets", () => {
    const codes = MARKET_OPTIONS.map((m) => m.code)
    expect(codes).toContain("US")
    expect(codes).toContain("CN")
    expect(codes).toContain("HK")
    expect(codes).toContain("FUND")
    expect(codes).toContain("COMMODITY_CN")
    expect(codes).toContain("COMMODITY_INTL")
    expect(codes).toContain("CRYPTO")
    expect(codes).toContain("EXCHANGE")
  })

  it("each option has code and name", () => {
    for (const opt of MARKET_OPTIONS) {
      expect(opt.code).toBeTruthy()
      expect(opt.name).toBeTruthy()
    }
  })

  it("EXCHANGE option has correct properties", () => {
    const exchange = MARKET_OPTIONS.find((m) => m.code === "EXCHANGE")
    expect(exchange).toBeDefined()
    expect(exchange?.name).toBe("汇率")
  })

  it("has unique codes", () => {
    const codes = MARKET_OPTIONS.map((m) => m.code)
    const uniqueCodes = new Set(codes)
    expect(codes.length).toBe(uniqueCodes.size)
  })
})

describe("BENCHMARK_OPTIONS", () => {
  it("includes CSIA500 with expected label", () => {
    const csiA500 = BENCHMARK_OPTIONS.find((b) => b.id === "CSIA500")
    expect(csiA500).toBeDefined()
    expect(csiA500?.label).toBe("中证 A500")
  })

  it("has unique ids", () => {
    const ids = BENCHMARK_OPTIONS.map((b) => b.id)
    const uniqueIds = new Set(ids)
    expect(ids.length).toBe(uniqueIds.size)
  })
})
