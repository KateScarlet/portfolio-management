import { HoldingLot, MergedHolding } from "../../types"
import { toDecimal } from "../../utils"

export interface LotGroup {
  name: string
  lots: HoldingLot[]
  holdingId: string
}

export function parseNonNegativeDecimal(value: string) {
  const trimmed = value.trim()
  if (!trimmed) return null
  try {
    const parsed = toDecimal(trimmed)
    return parsed.isFinite() && !parsed.isNaN() && !parsed.isNegative() ? parsed : null
  } catch {
    return null
  }
}

export function getHoldingIds(h: MergedHolding): string[] {
  return h.accounts && h.accounts.length > 0 ? h.accounts.map((a) => a.holdingId) : [h.id]
}

export function computeCost(costPriceStr: string, sharesStr: string): string {
  try {
    const p = toDecimal(costPriceStr)
    const s = toDecimal(sharesStr)
    return p.times(s).toString()
  } catch {
    return "0"
  }
}
