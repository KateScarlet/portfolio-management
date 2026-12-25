import Decimal from "decimal.js"
import type {
  Holding,
  MergedHoldingAccount,
  PortfolioTagTarget,
  Tag,
  TagUntaggedSummary,
} from "../types"
import { toDecimal } from "../utils"

export type TagBreakdownHoldingInput = Pick<
  Holding,
  "id" | "currency" | "value" | "cost" | "tags"
> & {
  hidden?: boolean
  accounts?: Pick<MergedHoldingAccount, "holdingId" | "value" | "cost" | "tags" | "hidden">[]
}

export interface PortfolioTagBreakdownItem {
  tag: Tag
  value: string
  cost: string
  profit: string
  returnRate: number | null
  weight: number
  holdingCount: number
  targetPct: number | null
  driftPct: number | null
  isDrifted: boolean
  deltaValue: string | null
}

export interface PortfolioTagBreakdown {
  holdingsTotal: string
  allRatesAvailable: boolean
  groups: string[]
  items: PortfolioTagBreakdownItem[]
  untagged: TagUntaggedSummary
  groupUntagged: Record<string, TagUntaggedSummary>
  groupTargetSums: Record<string, number>
}

interface Bucket {
  value: Decimal
  cost: Decimal
  count: number
}

function finalizeUntagged(b: Bucket, total: Decimal): TagUntaggedSummary {
  const profit = b.value.minus(b.cost)
  const returnRate = b.cost.gt(0) ? profit.div(b.cost).toNumber() : null
  const weight = total.gt(0) ? b.value.div(total).toNumber() : 0
  return {
    value: b.value.toString(),
    cost: b.cost.toString(),
    profit: profit.toString(),
    returnRate,
    weight,
    holdingCount: b.count,
  }
}

export function sortTags(tags: Tag[]): Tag[] {
  return [...tags].sort((a, b) => {
    const aEmpty = !a.groupName
    const bEmpty = !b.groupName
    if (aEmpty !== bEmpty) return aEmpty ? 1 : -1
    if (a.groupName !== b.groupName) return a.groupName.localeCompare(b.groupName, "zh-CN")
    if (a.sortOrder !== b.sortOrder) return a.sortOrder - b.sortOrder
    if (a.name !== b.name) return a.name.localeCompare(b.name, "zh-CN")
    return a.id.localeCompare(b.id)
  })
}

export function computePortfolioTagBreakdown(
  holdings: TagBreakdownHoldingInput[],
  tags: Tag[],
  tagTargets: PortfolioTagTarget[],
  displayCurrency: string,
  exchangeRates: Record<string, string>,
  driftThreshold: number
): PortfolioTagBreakdown {
  const sortedTags = sortTags(tags)
  const tagById = new Map<string, Tag>()
  const groupSet = new Set<string>()
  const buckets = new Map<string, Bucket>()

  for (const tag of sortedTags) {
    tagById.set(tag.id, tag)
    groupSet.add(tag.groupName || "")
    buckets.set(tag.id, { value: new Decimal(0), cost: new Decimal(0), count: 0 })
  }

  const groups = Array.from(groupSet).sort((a, b) => {
    if (a === "" && b !== "") return 1
    if (a !== "" && b === "") return -1
    return a.localeCompare(b, "zh-CN")
  })

  const groupUntaggedBuckets = new Map<string, Bucket>()
  const groupTargetSums: Record<string, number> = {}
  for (const g of groups) {
    groupUntaggedBuckets.set(g, { value: new Decimal(0), cost: new Decimal(0), count: 0 })
    groupTargetSums[g] = 0
  }

  const targetByTagId = new Map<string, Decimal>()
  for (const t of tagTargets) {
    const pct = toDecimal(t.targetPct)
    if (!pct.isFinite() || pct.lte(0)) continue
    targetByTagId.set(t.tagId, pct)
    const tag = tagById.get(t.tagId)
    if (tag) {
      const grp = tag.groupName || ""
      groupTargetSums[grp] = new Decimal(groupTargetSums[grp] ?? 0).plus(pct).toNumber()
    }
  }

  const untaggedBucket: Bucket = { value: new Decimal(0), cost: new Decimal(0), count: 0 }
  let holdingsTotal = new Decimal(0)
  let allRatesAvailable = true

  const attributeSlice = (
    rawValue: string | undefined,
    rawCost: string | undefined,
    rawTags: Tag[] | undefined,
    rate: Decimal
  ) => {
    const val = toDecimal(rawValue).times(rate)
    const cost = toDecimal(rawCost).times(rate)
    holdingsTotal = holdingsTotal.plus(val)

    const validTags: Tag[] = []
    const seenIds = new Set<string>()
    for (const tg of rawTags ?? []) {
      if (seenIds.has(tg.id)) continue
      const canonical = tagById.get(tg.id) ?? tg
      seenIds.add(tg.id)
      validTags.push(canonical)
    }

    if (validTags.length === 0) {
      untaggedBucket.value = untaggedBucket.value.plus(val)
      untaggedBucket.cost = untaggedBucket.cost.plus(cost)
      untaggedBucket.count += 1
    }

    const presentGroups = new Set<string>()
    for (const tg of validTags) {
      const b = buckets.get(tg.id)
      if (!b) continue
      b.value = b.value.plus(val)
      b.cost = b.cost.plus(cost)
      b.count += 1
      presentGroups.add(tg.groupName || "")
    }

    for (const g of groups) {
      if (!presentGroups.has(g)) {
        const gb = groupUntaggedBuckets.get(g)!
        gb.value = gb.value.plus(val)
        gb.cost = gb.cost.plus(cost)
        gb.count += 1
      }
    }
  }

  for (const h of holdings) {
    const hasAccounts = Array.isArray(h.accounts) && h.accounts.length > 0
    const activeAccounts = hasAccounts ? h.accounts!.filter((acc) => !acc.hidden) : null
    if (activeAccounts ? activeAccounts.length === 0 : Boolean(h.hidden)) {
      continue
    }

    const cur = h.currency || "CNY"
    let rate = new Decimal(1)
    if (cur !== displayCurrency) {
      const rawRate = exchangeRates[cur]
      const parsed = rawRate ? toDecimal(rawRate) : null
      if (!parsed || !parsed.isFinite() || parsed.lte(0)) {
        allRatesAvailable = false
        continue
      }
      rate = parsed
    }

    if (activeAccounts) {
      for (const acc of activeAccounts) {
        attributeSlice(acc.value, acc.cost, acc.tags, rate)
      }
    } else {
      attributeSlice(h.value, h.cost, h.tags, rate)
    }
  }

  const thresholdD = toDecimal(driftThreshold)
  const items: PortfolioTagBreakdownItem[] = sortedTags.map((tag) => {
    const b = buckets.get(tag.id)!
    const profit = b.value.minus(b.cost)
    const returnRate = b.cost.gt(0) ? profit.div(b.cost).toNumber() : null
    const weight = holdingsTotal.gt(0) ? b.value.div(holdingsTotal).toNumber() : 0
    const weightPct = holdingsTotal.gt(0) ? b.value.div(holdingsTotal).times(100) : new Decimal(0)
    const targetD = targetByTagId.get(tag.id) ?? null
    const driftD = targetD !== null ? weightPct.minus(targetD) : null
    const isDrifted = driftD !== null && driftD.abs().gt(thresholdD)
    const deltaValue =
      targetD !== null && holdingsTotal.gt(0)
        ? targetD.div(100).times(holdingsTotal).minus(b.value).toString()
        : null

    return {
      tag,
      value: b.value.toString(),
      cost: b.cost.toString(),
      profit: profit.toString(),
      returnRate,
      weight,
      holdingCount: b.count,
      targetPct: targetD !== null ? targetD.toNumber() : null,
      driftPct: driftD !== null ? driftD.toNumber() : null,
      isDrifted,
      deltaValue,
    }
  })

  const groupUntagged: Record<string, TagUntaggedSummary> = {}
  for (const g of groups) {
    groupUntagged[g] = finalizeUntagged(groupUntaggedBuckets.get(g)!, holdingsTotal)
  }

  return {
    holdingsTotal: holdingsTotal.toString(),
    allRatesAvailable,
    groups,
    items,
    untagged: finalizeUntagged(untaggedBucket, holdingsTotal),
    groupUntagged,
    groupTargetSums,
  }
}

export function groupLabel(groupName: string): string {
  return groupName === "" ? "未分组" : groupName
}
