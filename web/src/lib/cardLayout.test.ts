import { describe, expect, it } from "vite-plus/test"
import {
  DEFAULT_PORTFOLIO_CARD_LAYOUT,
  getCardColSpanClass,
  moveCardByOffset,
  normalizeCardLayout,
  reorderCardLayout,
  toggleCardWidth,
} from "./cardLayout"

describe("cardLayout", () => {
  it("normalizes partial, duplicate, or invalid layouts back to all 5 cards", () => {
    const normalized = normalizeCardLayout([
      { id: "holdings", width: "compact" },
      { id: "holdings", width: "full" },
      { id: "unknown", width: "full" },
      { id: "dashboard", width: "invalid" },
    ])
    expect(normalized.map((c) => c.id)).toEqual([
      "holdings",
      "dashboard",
      "rebalance",
      "performance",
      "history",
    ])
    expect(normalized[0].width).toBe("compact")
    expect(normalized[1].width).toBe("compact")
  })

  it("reorders cards by drag-and-drop and offset", () => {
    const dragged = reorderCardLayout(DEFAULT_PORTFOLIO_CARD_LAYOUT, "holdings", "dashboard")
    expect(dragged.map((c) => c.id)).toEqual([
      "holdings",
      "dashboard",
      "rebalance",
      "performance",
      "history",
    ])

    const movedDown = moveCardByOffset(dragged, "holdings", 1)
    expect(movedDown.map((c) => c.id)).toEqual([
      "dashboard",
      "holdings",
      "rebalance",
      "performance",
      "history",
    ])
  })

  it("preserves 5/7 split when dashboard and rebalance are adjacent compact cards", () => {
    expect(getCardColSpanClass(DEFAULT_PORTFOLIO_CARD_LAYOUT, 0)).toBe("lg:col-span-5")
    expect(getCardColSpanClass(DEFAULT_PORTFOLIO_CARD_LAYOUT, 1)).toBe("lg:col-span-7")
    expect(getCardColSpanClass(DEFAULT_PORTFOLIO_CARD_LAYOUT, 2)).toBe("lg:col-span-12")

    const toggled = toggleCardWidth(DEFAULT_PORTFOLIO_CARD_LAYOUT, "performance")
    expect(getCardColSpanClass(toggled, 2)).toBe("lg:col-span-6")
  })
})
