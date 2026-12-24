export type PortfolioCardId = "dashboard" | "rebalance" | "performance" | "holdings" | "history"

export type CardWidth = "compact" | "full"

export interface PortfolioCardLayoutItem {
  id: PortfolioCardId
  width: CardWidth
}

export const PORTFOLIO_CARD_META: Record<
  PortfolioCardId,
  { label: string; defaultWidth: CardWidth }
> = {
  dashboard: { label: "资产概览", defaultWidth: "compact" },
  rebalance: { label: "再平衡配置", defaultWidth: "compact" },
  performance: { label: "收益走势", defaultWidth: "full" },
  holdings: { label: "资产明细", defaultWidth: "full" },
  history: { label: "历史快照", defaultWidth: "full" },
}

export const DEFAULT_PORTFOLIO_CARD_LAYOUT: PortfolioCardLayoutItem[] = [
  { id: "dashboard", width: "compact" },
  { id: "rebalance", width: "compact" },
  { id: "performance", width: "full" },
  { id: "holdings", width: "full" },
  { id: "history", width: "full" },
]

const STORAGE_KEY_PREFIX = "portfolio_card_layout_v1"

function getStorageKey(userId?: string): string {
  return userId ? `${STORAGE_KEY_PREFIX}:${userId}` : STORAGE_KEY_PREFIX
}

export function normalizeCardLayout(raw: unknown): PortfolioCardLayoutItem[] {
  if (!Array.isArray(raw)) {
    return DEFAULT_PORTFOLIO_CARD_LAYOUT.map((item) => ({ ...item }))
  }

  const seen = new Set<PortfolioCardId>()
  const result: PortfolioCardLayoutItem[] = []

  for (const entry of raw) {
    if (!entry || typeof entry !== "object") continue
    const id = (entry as { id?: unknown }).id
    if (typeof id !== "string" || !(id in PORTFOLIO_CARD_META)) continue
    const cardId = id as PortfolioCardId
    if (seen.has(cardId)) continue
    seen.add(cardId)

    const rawWidth = (entry as { width?: unknown }).width
    const width: CardWidth =
      rawWidth === "compact" || rawWidth === "full"
        ? rawWidth
        : PORTFOLIO_CARD_META[cardId].defaultWidth
    result.push({ id: cardId, width })
  }

  for (const def of DEFAULT_PORTFOLIO_CARD_LAYOUT) {
    if (!seen.has(def.id)) {
      result.push({ ...def })
    }
  }

  return result
}

export function loadCardLayout(userId?: string): PortfolioCardLayoutItem[] {
  try {
    const raw = localStorage.getItem(getStorageKey(userId))
    if (!raw) return DEFAULT_PORTFOLIO_CARD_LAYOUT.map((item) => ({ ...item }))
    return normalizeCardLayout(JSON.parse(raw))
  } catch {
    return DEFAULT_PORTFOLIO_CARD_LAYOUT.map((item) => ({ ...item }))
  }
}

export function saveCardLayout(layout: PortfolioCardLayoutItem[], userId?: string): void {
  try {
    localStorage.setItem(getStorageKey(userId), JSON.stringify(layout))
  } catch {
    // Ignore storage quota or private-mode errors
  }
}

export function reorderCardLayout(
  layout: PortfolioCardLayoutItem[],
  fromId: PortfolioCardId,
  toId: PortfolioCardId
): PortfolioCardLayoutItem[] {
  if (fromId === toId) return layout
  const fromIdx = layout.findIndex((item) => item.id === fromId)
  const toIdx = layout.findIndex((item) => item.id === toId)
  if (fromIdx === -1 || toIdx === -1) return layout
  const next = layout.slice()
  const [moved] = next.splice(fromIdx, 1)
  next.splice(toIdx, 0, moved)
  return next
}

export function moveCardByOffset(
  layout: PortfolioCardLayoutItem[],
  id: PortfolioCardId,
  delta: -1 | 1
): PortfolioCardLayoutItem[] {
  const idx = layout.findIndex((item) => item.id === id)
  const targetIdx = idx + delta
  if (idx === -1 || targetIdx < 0 || targetIdx >= layout.length) return layout
  const next = layout.slice()
  const [moved] = next.splice(idx, 1)
  next.splice(targetIdx, 0, moved)
  return next
}

export function toggleCardWidth(
  layout: PortfolioCardLayoutItem[],
  id: PortfolioCardId
): PortfolioCardLayoutItem[] {
  return layout.map((item) =>
    item.id === id ? { ...item, width: item.width === "full" ? "compact" : "full" } : item
  )
}

/**
 * Returns the desktop 12-column span class for a card.
 * Preserves the classic 5/7 split whenever `dashboard` and `rebalance` are both
 * compact and sit adjacent to each other; otherwise compact cards use 6 columns.
 */
export function getCardColSpanClass(
  layout: PortfolioCardLayoutItem[],
  index: number
): string {
  const item = layout[index]
  if (!item || item.width === "full") {
    return "lg:col-span-12"
  }
  const prev = layout[index - 1]
  const next = layout[index + 1]
  const adjacentCompact = (other?: PortfolioCardLayoutItem, expectedId?: PortfolioCardId) =>
    other?.width === "compact" && other.id === expectedId

  if (
    item.id === "dashboard" &&
    (adjacentCompact(prev, "rebalance") || adjacentCompact(next, "rebalance"))
  ) {
    return "lg:col-span-5"
  }
  if (
    item.id === "rebalance" &&
    (adjacentCompact(prev, "dashboard") || adjacentCompact(next, "dashboard"))
  ) {
    return "lg:col-span-7"
  }
  return "lg:col-span-6"
}
