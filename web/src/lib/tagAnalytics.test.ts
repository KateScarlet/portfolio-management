import { describe, expect, it } from "vite-plus/test"
import type { PortfolioTagTarget, Tag } from "../types"
import { computePortfolioTagBreakdown } from "./tagAnalytics"

const TAG_US: Tag = {
  id: "t-us",
  userId: "u-1",
  name: "美股",
  groupName: "地区",
  color: "#4F46E5",
  sortOrder: 0,
  createdAt: "",
}

const TAG_CN: Tag = {
  id: "t-cn",
  userId: "u-1",
  name: "A股",
  groupName: "地区",
  color: "#EF4444",
  sortOrder: 1,
  createdAt: "",
}

const TAG_TECH: Tag = {
  id: "t-tech",
  userId: "u-1",
  name: "科技",
  groupName: "行业",
  color: "#0EA5E9",
  sortOrder: 0,
  createdAt: "",
}

const TAG_CORE: Tag = {
  id: "t-core",
  userId: "u-1",
  name: "底仓",
  groupName: "",
  color: "#10B981",
  sortOrder: 0,
  createdAt: "",
}

describe("computePortfolioTagBreakdown", () => {
  it("converts currencies, handles multi-tag holdings, and avoids double-counting group untagged", () => {
    const holdings = [
      // 100 USD * 7 = 700 CNY, cost 50 USD * 7 = 350 CNY -> 美股 + A股 (same group!) + 科技
      {
        id: "h-1",
        currency: "USD",
        value: "100",
        cost: "50",
        tags: [TAG_US, TAG_CN, TAG_TECH],
      },
      // 300 CNY, untagged
      {
        id: "h-2",
        currency: "CNY",
        value: "300",
        cost: "300",
        tags: [],
      },
    ]

    const targets: PortfolioTagTarget[] = [
      { portfolioId: "p-1", tagId: "t-us", userId: "u-1", targetPct: "60", updatedAt: "" },
      { portfolioId: "p-1", tagId: "t-cn", userId: "u-1", targetPct: "40", updatedAt: "" },
      { portfolioId: "p-1", tagId: "t-tech", userId: "u-1", targetPct: "80", updatedAt: "" },
    ]

    const res = computePortfolioTagBreakdown(
      holdings,
      [TAG_US, TAG_CN, TAG_TECH, TAG_CORE],
      targets,
      "CNY",
      { USD: "7" },
      5
    )

    expect(res.holdingsTotal).toBe("1000")
    expect(res.allRatesAvailable).toBe(true)
    expect(res.groups).toEqual(["地区", "行业", ""])
    expect(res.groupTargetSums["地区"]).toBe(100)
    expect(res.groupTargetSums["行业"]).toBe(80)

    const us = res.items.find((i) => i.tag.id === "t-us")!
    expect(us.value).toBe("700")
    expect(us.cost).toBe("350")
    expect(us.profit).toBe("350")
    expect(us.returnRate).toBeCloseTo(1)
    expect(us.weight).toBeCloseTo(0.7)
    expect(us.targetPct).toBe(60)
    expect(us.driftPct).toBeCloseTo(10)
    expect(us.isDrifted).toBe(true)
    expect(us.deltaValue).toBe("-100")

    const tech = res.items.find((i) => i.tag.id === "t-tech")!
    expect(tech.driftPct).toBeCloseTo(-10)
    expect(tech.deltaValue).toBe("100")

    // h-1 had two tags in "地区", so untagged in "地区" must strictly be h-2 (300 CNY)
    expect(res.groupUntagged["地区"].value).toBe("300")
    expect(res.groupUntagged["地区"].holdingCount).toBe(1)
    // No holdings have ungrouped tags -> all 1000 CNY untagged in ""
    expect(res.groupUntagged[""].value).toBe("1000")
    expect(res.groupUntagged[""].holdingCount).toBe(2)
    // Global untagged is strictly h-2
    expect(res.untagged.value).toBe("300")
    expect(res.untagged.holdingCount).toBe(1)
  })

  it("flags missing FX rates and excludes unconvertible holdings cleanly", () => {
    const res = computePortfolioTagBreakdown(
      [
        { id: "h-1", currency: "USD", value: "100", cost: "50", tags: [TAG_US] },
        { id: "h-2", currency: "CNY", value: "200", cost: "200", tags: [TAG_CN] },
      ],
      [TAG_US, TAG_CN],
      [],
      "CNY",
      {},
      5
    )

    expect(res.allRatesAvailable).toBe(false)
    expect(res.holdingsTotal).toBe("200")
    expect(res.items.find((i) => i.tag.id === "t-us")?.value).toBe("0")
    expect(res.items.find((i) => i.tag.id === "t-cn")?.weight).toBeCloseTo(1)
  })

  it("respects drift threshold boundary without false drift alerts", () => {
    const res = computePortfolioTagBreakdown(
      [
        { id: "h-1", currency: "CNY", value: "550", cost: "500", tags: [TAG_US] },
        { id: "h-2", currency: "CNY", value: "450", cost: "450", tags: [TAG_CN] },
      ],
      [TAG_US, TAG_CN],
      [{ portfolioId: "p-1", tagId: "t-us", userId: "u-1", targetPct: "50", updatedAt: "" }],
      "CNY",
      {},
      5
    )
    const us = res.items.find((i) => i.tag.id === "t-us")!
    expect(us.driftPct).toBeCloseTo(5)
    expect(us.isDrifted).toBe(false)
  })

  it("attributes merged holdings per account slice instead of duplicating top-level totals", () => {
    // Same symbol held across 3 accounts (one tagged 美股, one tagged 底仓, one untagged, plus one hidden):
    // top-level tags is the union [TAG_US, TAG_CORE] and top-level value/cost is the sum of visible accounts.
    const res = computePortfolioTagBreakdown(
      [
        {
          id: "h-merged",
          currency: "USD",
          value: "1000",
          cost: "800",
          tags: [TAG_US, TAG_CORE],
          accounts: [
            { holdingId: "h-a", value: "600", cost: "500", tags: [TAG_US] },
            { holdingId: "h-b", value: "300", cost: "200", tags: [TAG_CORE] },
            { holdingId: "h-c", value: "100", cost: "100", tags: [] },
            { holdingId: "h-hidden", value: "999", cost: "999", tags: [TAG_US], hidden: true },
          ],
        },
      ],
      [TAG_US, TAG_CORE],
      [],
      "CNY",
      { USD: "7" },
      5
    )

    // Total visible holdings: (600 + 300 + 100) * 7 = 7000
    expect(res.holdingsTotal).toBe("7000")

    const us = res.items.find((i) => i.tag.id === "t-us")!
    expect(us.value).toBe("4200")
    expect(us.cost).toBe("3500")
    expect(us.holdingCount).toBe(1)
    expect(us.weight).toBeCloseTo(0.6)

    const core = res.items.find((i) => i.tag.id === "t-core")!
    expect(core.value).toBe("2100")
    expect(core.cost).toBe("1400")
    expect(core.holdingCount).toBe(1)
    expect(core.weight).toBeCloseTo(0.3)

    // Global untagged is strictly h-c (100 * 7 = 700)
    expect(res.untagged.value).toBe("700")
    expect(res.untagged.cost).toBe("700")
    expect(res.untagged.holdingCount).toBe(1)

    // Group "地区" untagged is h-b + h-c = (300 + 100) * 7 = 2800
    expect(res.groupUntagged["地区"].value).toBe("2800")
    expect(res.groupUntagged["地区"].cost).toBe("2100")
    expect(res.groupUntagged["地区"].holdingCount).toBe(2)

    // Ungrouped "" untagged is h-a + h-c = (600 + 100) * 7 = 4900
    expect(res.groupUntagged[""].value).toBe("4900")
    expect(res.groupUntagged[""].cost).toBe("4200")
    expect(res.groupUntagged[""].holdingCount).toBe(2)
  })
})
