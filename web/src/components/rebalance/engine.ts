import Decimal from "decimal.js"
import { AssetId, AssetInfo, ASSET_DEFINITIONS, MergedHolding } from "../../types"
import { formatCurrencyByCode, formatShares, toDecimal } from "../../utils"

export type RebalanceMode = "standard" | "buy-only" | "sell-only"
export type RebalanceAction = "buy" | "sell" | "keep"

export interface HoldingTradeSuggestion {
  holdingId: string
  symbol: string
  name: string
  currency: string
  action: "buy" | "sell"
  amountDisplay: string
  amountNative: string | null
  unitPrice: string | null
  estimatedShares: string | null
  rateMissing: boolean
}

export interface RebalanceItem {
  id: AssetId
  def: AssetInfo
  targetPct: number
  currentPct: number
  currentValue: string
  targetValue: string
  difference: string
  driftPct: number
  isBalanced: boolean
  action: RebalanceAction
  suggestedDelta: string
  projectedValue: string
  projectedPct: number
  projectedDriftPct: number
  holdingSuggestions: HoldingTradeSuggestion[]
}

export interface RebalancePlan {
  mode: RebalanceMode
  investedTotal: string
  unallocatedCash: string
  cashInput: string
  projectedTotal: string
  items: RebalanceItem[]
  allBalanced: boolean
  maxDriftPct: number
  projectedMaxDriftPct: number
  totalBuy: string
  totalSell: string
  totalTurnover: string
  fullRebalanceCashNeeded: string
  hasTargetMismatch: boolean
}

export interface ComputeRebalanceInput {
  assets: Record<AssetId, string>
  total: string
  driftThreshold: number
  targetPcts: Record<AssetId, number>
  mode: RebalanceMode
  cashAmount?: string
  holdings?: MergedHolding[]
  availableFundsTotal?: string
  displayCurrency: string
  exchangeRates?: Record<string, string>
}

const ASSET_IDS = Object.keys(ASSET_DEFINITIONS) as AssetId[]
const DUST_THRESHOLD = new Decimal("0.01")

function safeNonNegativeDecimal(value?: string): Decimal {
  if (!value || !value.trim()) return new Decimal(0)
  try {
    const parsed = toDecimal(value.trim())
    if (!parsed.isFinite() || parsed.isNaN() || parsed.isNegative()) return new Decimal(0)
    return parsed
  } catch {
    return new Decimal(0)
  }
}

function getRate(
  currency: string,
  displayCurrency: string,
  exchangeRates: Record<string, string>
): { rate: Decimal; missing: boolean } {
  if (!currency || currency === displayCurrency) {
    return { rate: new Decimal(1), missing: false }
  }
  const raw = exchangeRates[currency]
  if (!raw) return { rate: new Decimal(1), missing: true }
  try {
    const parsed = toDecimal(raw)
    if (!parsed.isFinite() || parsed.lte(0)) {
      return { rate: new Decimal(1), missing: true }
    }
    return { rate: parsed, missing: false }
  } catch {
    return { rate: new Decimal(1), missing: true }
  }
}

function computeHoldingSuggestions(
  assetId: AssetId,
  action: RebalanceAction,
  absDelta: Decimal,
  holdings: MergedHolding[] | undefined,
  displayCurrency: string,
  exchangeRates: Record<string, string>
): HoldingTradeSuggestion[] {
  if (!holdings || holdings.length === 0 || action === "keep" || absDelta.lt(DUST_THRESHOLD)) {
    return []
  }

  const categoryHoldings = holdings.filter((h) => h.assetId === assetId)
  if (categoryHoldings.length === 0) return []

  const enriched = categoryHoldings.map((h) => {
    const currency = h.currency || "CNY"
    const { rate, missing } = getRate(currency, displayCurrency, exchangeRates)
    const valueNative = safeNonNegativeDecimal(h.value)
    const valueDisplay = missing ? new Decimal(0) : valueNative.times(rate)
    const shares = safeNonNegativeDecimal(h.shares)
    const priceRaw = safeNonNegativeDecimal(h.price)
    const unitPrice = priceRaw.gt(0)
      ? priceRaw
      : shares.gt(0) && valueNative.gt(0)
        ? valueNative.div(shares)
        : null

    return {
      holding: h,
      currency,
      rate,
      rateMissing: missing,
      valueNative,
      valueDisplay,
      shares,
      unitPrice,
    }
  })

  const pool =
    action === "sell"
      ? enriched.filter((entry) => entry.valueDisplay.gt(0) && !entry.rateMissing)
      : enriched

  if (pool.length === 0) return []

  const totalWeight = pool.reduce((sum, entry) => sum.plus(entry.valueDisplay), new Decimal(0))
  const equalWeight = totalWeight.isZero()

  const suggestions: HoldingTradeSuggestion[] = []
  for (const entry of pool) {
    let amountDisplay = equalWeight
      ? absDelta.div(pool.length)
      : absDelta.times(entry.valueDisplay).div(totalWeight)

    if (action === "sell" && amountDisplay.gt(entry.valueDisplay)) {
      amountDisplay = entry.valueDisplay
    }

    if (pool.length > 1 && amountDisplay.lt(DUST_THRESHOLD)) {
      continue
    }

    const amountNative = entry.rateMissing ? null : amountDisplay.div(entry.rate)
    let estimatedShares =
      amountNative && entry.unitPrice && entry.unitPrice.gt(0)
        ? amountNative.div(entry.unitPrice)
        : null

    if (
      action === "sell" &&
      estimatedShares &&
      entry.shares.gt(0) &&
      estimatedShares.gt(entry.shares)
    ) {
      estimatedShares = entry.shares
    }

    suggestions.push({
      holdingId: entry.holding.id,
      symbol: entry.holding.symbol || "",
      name: entry.holding.name || entry.holding.symbol || "手工资产",
      currency: entry.currency,
      action,
      amountDisplay: amountDisplay.toString(),
      amountNative: amountNative ? amountNative.toString() : null,
      unitPrice: entry.unitPrice ? entry.unitPrice.toString() : null,
      estimatedShares: estimatedShares ? estimatedShares.toString() : null,
      rateMissing: entry.rateMissing,
    })
  }

  return suggestions
}

export function computeRebalancePlan(input: ComputeRebalanceInput): RebalancePlan {
  const {
    assets,
    total,
    driftThreshold,
    targetPcts,
    mode,
    cashAmount,
    holdings,
    availableFundsTotal,
    displayCurrency,
    exchangeRates = {},
  } = input

  const values: Record<AssetId, Decimal> = {
    stocks: safeNonNegativeDecimal(assets.stocks),
    bonds: safeNonNegativeDecimal(assets.bonds),
    cash: safeNonNegativeDecimal(assets.cash),
    commodities: safeNonNegativeDecimal(assets.commodities),
  }
  const investedTotal = ASSET_IDS.reduce((sum, id) => sum.plus(values[id]), new Decimal(0))
  const totalD = safeNonNegativeDecimal(total)
  const unallocatedCash =
    availableFundsTotal !== undefined
      ? safeNonNegativeDecimal(availableFundsTotal)
      : Decimal.max(0, totalD.minus(investedTotal))

  const targetSum = ASSET_IDS.reduce((sum, id) => sum + (targetPcts[id] || 0), 0)
  const hasTargetMismatch = Math.abs(targetSum - 100) > 0.01

  const weights: Record<AssetId, Decimal> = {
    stocks: new Decimal(0),
    bonds: new Decimal(0),
    cash: new Decimal(0),
    commodities: new Decimal(0),
  }
  if (targetSum > 0) {
    for (const id of ASSET_IDS) {
      weights[id] = new Decimal(Math.max(0, targetPcts[id] || 0)).div(targetSum)
    }
  }

  // Minimum fresh cash required to achieve exact target weights with zero selling.
  let maxImpliedTotal = new Decimal(0)
  if (targetSum > 0) {
    for (const id of ASSET_IDS) {
      if (weights[id].gt(0)) {
        const implied = values[id].div(weights[id])
        if (implied.gt(maxImpliedTotal)) {
          maxImpliedTotal = implied
        }
      }
    }
  }
  const fullRebalanceCashNeeded = Decimal.max(0, maxImpliedTotal.minus(investedTotal))

  const parsedCash = safeNonNegativeDecimal(cashAmount)
  const deltas: Record<AssetId, Decimal> = {
    stocks: new Decimal(0),
    bonds: new Decimal(0),
    cash: new Decimal(0),
    commodities: new Decimal(0),
  }
  const targetValues: Record<AssetId, Decimal> = {
    stocks: new Decimal(0),
    bonds: new Decimal(0),
    cash: new Decimal(0),
    commodities: new Decimal(0),
  }
  const actions: Record<AssetId, RebalanceAction> = {
    stocks: "keep",
    bonds: "keep",
    cash: "keep",
    commodities: "keep",
  }
  const balancedFlags: Record<AssetId, boolean> = {
    stocks: true,
    bonds: true,
    cash: true,
    commodities: true,
  }

  let cashInputUsed = new Decimal(0)
  let projectedTotal = totalD

  if (mode === "standard") {
    cashInputUsed = parsedCash
    const baseTotal = totalD
    projectedTotal = Decimal.max(0, baseTotal.plus(cashInputUsed))

    for (const id of ASSET_IDS) {
      const targetPct = targetPcts[id] || 0
      const currentValue = values[id]
      const currentPct = baseTotal.gt(0) ? currentValue.div(baseTotal).toNumber() : 0
      const targetValue = projectedTotal.times(targetPct).div(100)
      const diff = targetValue.minus(currentValue)
      const driftPct = currentPct * 100 - targetPct
      const isBalanced = cashInputUsed.isZero()
        ? Math.abs(driftPct) < driftThreshold
        : diff.abs().lt(DUST_THRESHOLD)
      const action: RebalanceAction = !isBalanced
        ? diff.gt(0)
          ? "buy"
          : diff.lt(0)
            ? "sell"
            : "keep"
        : "keep"

      targetValues[id] = targetValue
      balancedFlags[id] = isBalanced
      actions[id] = action
      deltas[id] = action !== "keep" ? diff : new Decimal(0)
    }
  } else if (mode === "buy-only") {
    const budget = parsedCash
    cashInputUsed = budget
    projectedTotal = investedTotal.plus(budget)

    const buys: Record<AssetId, Decimal> = {
      stocks: new Decimal(0),
      bonds: new Decimal(0),
      cash: new Decimal(0),
      commodities: new Decimal(0),
    }

    if (budget.gt(0) && targetSum > 0) {
      let active = ASSET_IDS.filter((id) => weights[id].gt(0))
      while (active.length > 0) {
        const va = active.reduce((sum, id) => sum.plus(values[id]), new Decimal(0))
        const wa = active.reduce((sum, id) => sum.plus(weights[id]), new Decimal(0))
        if (wa.isZero()) break
        const targetPool = va.plus(budget)
        const nextActive = active.filter((id) =>
          values[id].lt(targetPool.times(weights[id]).div(wa))
        )
        if (nextActive.length === active.length) {
          for (const id of active) {
            const target = targetPool.times(weights[id]).div(wa)
            buys[id] = Decimal.max(0, target.minus(values[id]))
          }
          break
        }
        active = nextActive
      }
    }

    for (const id of ASSET_IDS) {
      const targetPct = targetPcts[id] || 0
      const currentPct = investedTotal.gt(0) ? values[id].div(investedTotal).toNumber() : 0
      const driftPct = currentPct * 100 - targetPct
      const rawBuy = buys[id].gte(DUST_THRESHOLD) ? buys[id] : new Decimal(0)
      const action: RebalanceAction = rawBuy.gte(DUST_THRESHOLD) ? "buy" : "keep"

      targetValues[id] = projectedTotal.times(targetPct).div(100)
      deltas[id] = rawBuy
      actions[id] = action
      balancedFlags[id] = action === "keep" && Math.abs(driftPct) < driftThreshold
    }
  } else {
    // sell-only / withdrawal dual water-filling
    const withdraw = Decimal.min(parsedCash, investedTotal)
    cashInputUsed = withdraw
    projectedTotal = Decimal.max(0, investedTotal.minus(withdraw))

    const sells: Record<AssetId, Decimal> = {
      stocks: new Decimal(0),
      bonds: new Decimal(0),
      cash: new Decimal(0),
      commodities: new Decimal(0),
    }

    if (withdraw.gt(0)) {
      let rem = withdraw
      const zeroTarget = ASSET_IDS.filter((id) => weights[id].isZero() && values[id].gt(0))
      const zeroTotal = zeroTarget.reduce((sum, id) => sum.plus(values[id]), new Decimal(0))

      if (zeroTotal.gt(0)) {
        if (zeroTotal.lte(rem)) {
          for (const id of zeroTarget) {
            sells[id] = values[id]
          }
          rem = rem.minus(zeroTotal)
        } else {
          for (const id of zeroTarget) {
            sells[id] = rem.times(values[id]).div(zeroTotal)
          }
          rem = new Decimal(0)
        }
      }

      if (rem.gt(0)) {
        let active = ASSET_IDS.filter((id) => weights[id].gt(0) && values[id].gt(0))
        while (active.length > 0) {
          const va = active.reduce((sum, id) => sum.plus(values[id]), new Decimal(0))
          const wa = active.reduce((sum, id) => sum.plus(weights[id]), new Decimal(0))
          if (wa.isZero()) break
          const targetPool = va.minus(rem)
          if (targetPool.lte(0)) {
            for (const id of active) {
              sells[id] = values[id]
            }
            break
          }
          const nextActive = active.filter((id) =>
            values[id].gt(targetPool.times(weights[id]).div(wa))
          )
          if (nextActive.length === active.length) {
            for (const id of active) {
              const target = targetPool.times(weights[id]).div(wa)
              sells[id] = Decimal.max(0, values[id].minus(target))
            }
            break
          }
          active = nextActive
        }
      }
    }

    for (const id of ASSET_IDS) {
      const targetPct = targetPcts[id] || 0
      const currentPct = investedTotal.gt(0) ? values[id].div(investedTotal).toNumber() : 0
      const driftPct = currentPct * 100 - targetPct
      const rawSell = sells[id].gte(DUST_THRESHOLD) ? sells[id] : new Decimal(0)
      const action: RebalanceAction = rawSell.gte(DUST_THRESHOLD) ? "sell" : "keep"

      targetValues[id] = projectedTotal.times(targetPct).div(100)
      deltas[id] = rawSell.neg()
      actions[id] = action
      balancedFlags[id] = action === "keep" && Math.abs(driftPct) < driftThreshold
    }
  }

  let totalBuy = new Decimal(0)
  let totalSell = new Decimal(0)
  let maxDriftPct = 0
  let projectedMaxDriftPct = 0

  const currentDenom = mode === "standard" ? totalD : investedTotal

  const items: RebalanceItem[] = ASSET_IDS.map((id) => {
    const def = ASSET_DEFINITIONS[id]
    const targetPct = targetPcts[id] || 0
    const currentValue = values[id]
    const currentPct = currentDenom.gt(0) ? currentValue.div(currentDenom).toNumber() : 0
    const driftPct = currentPct * 100 - targetPct
    const suggestedDelta = deltas[id]
    const projectedValue = Decimal.max(0, currentValue.plus(suggestedDelta))
    const projectedPct = projectedTotal.gt(0) ? projectedValue.div(projectedTotal).toNumber() : 0
    const projectedDriftPct = projectedPct * 100 - targetPct
    const difference = targetValues[id].minus(currentValue)
    const action = actions[id]

    if (suggestedDelta.gt(0)) totalBuy = totalBuy.plus(suggestedDelta)
    if (suggestedDelta.lt(0)) totalSell = totalSell.plus(suggestedDelta.abs())

    maxDriftPct = Math.max(maxDriftPct, Math.abs(driftPct))
    projectedMaxDriftPct = Math.max(projectedMaxDriftPct, Math.abs(projectedDriftPct))

    const holdingSuggestions = computeHoldingSuggestions(
      id,
      action,
      suggestedDelta.abs(),
      holdings,
      displayCurrency,
      exchangeRates
    )

    return {
      id,
      def,
      targetPct,
      currentPct,
      currentValue: currentValue.toString(),
      targetValue: targetValues[id].toString(),
      difference: difference.toString(),
      driftPct,
      isBalanced: balancedFlags[id],
      action,
      suggestedDelta: suggestedDelta.toString(),
      projectedValue: projectedValue.toString(),
      projectedPct,
      projectedDriftPct,
      holdingSuggestions,
    }
  })

  const allBalanced = items.every((item) => item.isBalanced)
  const totalTurnover = totalBuy.plus(totalSell)

  return {
    mode,
    investedTotal: investedTotal.toString(),
    unallocatedCash: unallocatedCash.toString(),
    cashInput: cashInputUsed.toString(),
    projectedTotal: projectedTotal.toString(),
    items,
    allBalanced,
    maxDriftPct,
    projectedMaxDriftPct,
    totalBuy: totalBuy.toString(),
    totalSell: totalSell.toString(),
    totalTurnover: totalTurnover.toString(),
    fullRebalanceCashNeeded: fullRebalanceCashNeeded.toString(),
    hasTargetMismatch,
  }
}

export function formatRebalancePlanText(plan: RebalancePlan, displayCurrency: string): string {
  const modeLabel =
    plan.mode === "standard" ? "标准买卖" : plan.mode === "buy-only" ? "只买不卖" : "提现减仓"

  const lines: string[] = [
    `再平衡方案（${modeLabel}）`,
    `最大偏离：${plan.maxDriftPct.toFixed(1)}% → ${plan.projectedMaxDriftPct.toFixed(1)}%`,
  ]

  if (toDecimal(plan.totalBuy).gt(0)) {
    lines.push(`预计买入：${formatCurrencyByCode(plan.totalBuy, displayCurrency)}`)
  }
  if (toDecimal(plan.totalSell).gt(0)) {
    lines.push(`预计卖出：${formatCurrencyByCode(plan.totalSell, displayCurrency)}`)
  }
  lines.push("")

  const actionable = plan.items.filter((item) => item.action !== "keep")
  if (actionable.length === 0) {
    lines.push("当前无需调整。")
    return lines.join("\n")
  }

  for (const item of actionable) {
    const verb = item.action === "buy" ? "买入" : "卖出"
    const amt = formatCurrencyByCode(
      toDecimal(item.suggestedDelta).abs().toString(),
      displayCurrency
    )
    lines.push(
      `• ${item.def.name}：${verb} ${amt}（${(item.currentPct * 100).toFixed(1)}% → ${(item.projectedPct * 100).toFixed(1)}%，目标 ${item.targetPct}%）`
    )
    for (const hs of item.holdingSuggestions) {
      const label = hs.symbol ? `${hs.symbol} ${hs.name}` : hs.name
      const nativeAmt =
        hs.amountNative && !hs.rateMissing
          ? formatCurrencyByCode(hs.amountNative, hs.currency)
          : formatCurrencyByCode(hs.amountDisplay, displayCurrency)
      const sharesPart = hs.estimatedShares ? `，约 ${formatShares(hs.estimatedShares)} 份` : ""
      lines.push(`  - ${label}：${verb} ${nativeAmt}${sharesPart}`)
    }
  }

  return lines.join("\n")
}
