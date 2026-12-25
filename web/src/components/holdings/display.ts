import type Decimal from "decimal.js"
import type { ColorScheme, MergedHolding } from "../../types"
import { getProfitColor, toDecimal } from "../../utils"
import { computeHoldingMetrics } from "./query"
import type { LotGroup } from "./utils"

export interface HoldingDisplayMetrics {
  currency: string
  weightPct: number | null
  value: Decimal
  cost: Decimal
  hasFiniteNumbers: boolean
  profit: Decimal
  isPositive: boolean
  profitColor: string
  hasCost: boolean
  hasDividends: boolean
  hasActivity: boolean
}

export function computeHoldingDisplay(
  h: MergedHolding,
  colorScheme: ColorScheme,
  displayCurrency: string,
  exchangeRates: Record<string, string>,
  portfolioTotalD: Decimal
): HoldingDisplayMetrics {
  const currency = h.currency || "CNY"
  const holdingMetrics = computeHoldingMetrics(h, displayCurrency, exchangeRates)
  const weightPct =
    portfolioTotalD.gt(0) && holdingMetrics.hasDisplayRate && holdingMetrics.valueDisplay.gt(0)
      ? holdingMetrics.valueDisplay.div(portfolioTotalD).times(100).toNumber()
      : null
  const value = toDecimal(h.value)
  const cost = toDecimal(h.cost)
  const hasFiniteNumbers = Number.isFinite(value.toNumber()) && Number.isFinite(cost.toNumber())
  const profit = value.minus(cost)
  const isPositive = profit.isPositive()
  const profitColor = profit.isZero() ? "text-[#767E8F]" : getProfitColor(isPositive, colorScheme)
  const hasCost = Boolean(h.cost && !cost.isZero())
  const hasDividends = toDecimal(h.totalDividends || "0").isPositive()
  const hasActivity =
    (h.lots && h.lots.length > 0) || !value.isZero() || !cost.isZero() || hasDividends

  return {
    currency,
    weightPct,
    value,
    cost,
    hasFiniteNumbers,
    profit,
    isPositive,
    profitColor,
    hasCost,
    hasDividends,
    hasActivity,
  }
}

export function buildLotGroupsByHolding(holdings: MergedHolding[]): Map<string, LotGroup[]> {
  const map = new Map<string, LotGroup[]>()
  for (const h of holdings) {
    const accs = ("accounts" in h ? h.accounts : null) || []
    if (accs.length > 1) {
      map.set(
        h.id,
        accs.map((acc) => ({
          name: acc.accountName || "未分配",
          lots: acc.lots || [],
          holdingId: acc.holdingId,
        }))
      )
    } else {
      map.set(h.id, [
        { name: accs[0]?.accountName || "未分配", lots: h.lots || [], holdingId: h.id },
      ])
    }
  }
  return map
}
