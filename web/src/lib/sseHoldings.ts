import Decimal from "decimal.js"
import type { MergedHolding } from "../types"
import type { PriceUpdatedData } from "../types/events"
import { toDecimal } from "../utils"

export function applyPriceUpdatesToHoldings(
  prev: MergedHolding[],
  updates: PriceUpdatedData["holdings"]
): MergedHolding[] {
  const byHoldingId = new Map<string, PriceUpdatedData["holdings"][number]>()
  const bySymbol = new Map<string, PriceUpdatedData["holdings"]>()

  for (const u of updates) {
    if (u.holdingId) byHoldingId.set(u.holdingId, u)
    const bucket = bySymbol.get(u.symbol)
    if (bucket) {
      bucket.push(u)
    } else {
      bySymbol.set(u.symbol, [u])
    }
  }

  return prev.map((h) => {
    const findMatch = (holdingId?: string) => {
      if (holdingId) {
        const byId = byHoldingId.get(holdingId)
        if (byId) return byId
      }
      return bySymbol
        .get(h.symbol)
        ?.find(
          (u) => (!u.market || u.market === h.market) && (!u.currency || u.currency === h.currency)
        )
    }

    if (h.accounts && h.accounts.length > 0) {
      let matchedPrice: string | null = null
      const updatedAccounts = h.accounts.map((acc) => {
        const u = findMatch(acc.holdingId)
        if (!u) return acc
        matchedPrice = String(u.price)
        return {
          ...acc,
          value: toDecimal(acc.shares).times(toDecimal(u.price)).toString(),
        }
      })
      if (matchedPrice === null) return h
      const mergedValue = updatedAccounts.reduce(
        (sum, acc) => sum.plus(toDecimal(acc.value)),
        new Decimal(0)
      )
      return {
        ...h,
        price: matchedPrice,
        value: mergedValue.toString(),
        accounts: updatedAccounts,
      }
    }

    const updated = findMatch(h.id)
    if (!updated) return h
    return {
      ...h,
      price: String(updated.price),
      value: toDecimal(h.shares).times(toDecimal(updated.price)).toString(),
    }
  })
}
