import { useState, useEffect, useCallback } from "react"
import React from "react"
import Decimal from "decimal.js"
import { ChevronDown, ChevronRight, LoaderCircle, Plus, X } from "lucide-react"
import {
  Account,
  ASSET_DEFINITIONS,
  Holding,
  HoldingWithAccount,
  Portfolio,
  ColorScheme,
} from "../types"
import {
  cn,
  formatCurrencyByCode,
  formatPrice,
  formatShares,
  formatPercent,
  getProfitColor,
  toDecimal,
} from "../utils"
import * as api from "../api"
import AddHoldingForm from "./AddHoldingForm"
import BuyModal from "./BuyModal"
import SellModal from "./SellModal"
import ConfirmDialog from "./ConfirmDialog"
import AssetIcon from "./AssetIcon"
import { useToast } from "./toast-context"
import {
  ACTION_PILL,
  ACTION_PILL_DANGER,
  BADGE_BUY,
  BADGE_CURRENCY,
  BADGE_NEUTRAL,
  BADGE_SELL,
  BTN_PRIMARY,
  BTN_SECONDARY,
  CARD_CLASS,
  CARD_HEADER_CLASS,
  SECTION_TITLE_CLASS,
  TABLE_HEAD_CLASS,
  TABLE_ROW_CLASS,
} from "./ui/styles"

interface Props {
  selectedAccount: Account | null
  colorScheme: ColorScheme
  portfolios: Portfolio[]
  currentPortfolio: Portfolio | null
  accounts: Account[]
  onAddHolding: (holding: Omit<Holding, "id">) => Promise<void>
  onRefreshAvailableFunds: () => Promise<void>
  onHoldingsChange?: () => Promise<void>
}

export default function AccountView({
  selectedAccount,
  colorScheme,
  portfolios: _portfolios,
  currentPortfolio,
  accounts,
  onAddHolding,
  onRefreshAvailableFunds,
  onHoldingsChange,
}: Props) {
  const { showToast } = useToast()
  const [holdings, setHoldings] = useState<HoldingWithAccount[] | null>(null)
  const [expandedId, setExpandedId] = useState<string | null>(null)
  const [isAdding, setIsAdding] = useState(false)
  const [buyingHolding, setBuyingHolding] = useState<HoldingWithAccount | null>(null)
  const [sellingHolding, setSellingHolding] = useState<HoldingWithAccount | null>(null)
  const [deletingHolding, setDeletingHolding] = useState<HoldingWithAccount | null>(null)

  const selectedAccountId = selectedAccount?.id

  const loadHoldings = useCallback(async () => {
    try {
      const data = await api.fetchAccountViewHoldings(undefined, selectedAccountId)
      setHoldings(data)
    } catch (e) {
      console.error("Failed to load account holdings", e)
      showToast(e instanceof Error ? e.message : "加载账户持仓失败", "error")
      setHoldings([])
    }
  }, [selectedAccountId, showToast])

  useEffect(() => {
    let cancelled = false
    api
      .fetchAccountViewHoldings(undefined, selectedAccountId)
      .then((data) => {
        if (!cancelled) setHoldings(data)
      })
      .catch((e) => {
        if (!cancelled) {
          showToast(e instanceof Error ? e.message : "加载账户持仓失败", "error")
          setHoldings([])
        }
      })
    return () => {
      cancelled = true
    }
  }, [selectedAccountId, showToast])

  const handleAddHolding = useCallback(
    async (h: Omit<Holding, "id">) => {
      await onAddHolding(h)
      await loadHoldings()
      await onRefreshAvailableFunds()
    },
    [onAddHolding, loadHoldings, onRefreshAvailableFunds]
  )

  const handleBuyConfirm = useCallback(async () => {
    await loadHoldings()
    await onRefreshAvailableFunds()
    await onHoldingsChange?.()
  }, [loadHoldings, onRefreshAvailableFunds, onHoldingsChange])

  const handleSellConfirm = useCallback(async () => {
    await loadHoldings()
    await onRefreshAvailableFunds()
    await onHoldingsChange?.()
  }, [loadHoldings, onRefreshAvailableFunds, onHoldingsChange])

  // Group holdings by account when viewing all accounts
  const showGrouped = !selectedAccount && holdings && holdings.length > 0
  const accountGroups = showGrouped
    ? (() => {
        const groups = new Map<
          string,
          { key: string; accountName: string; holdings: HoldingWithAccount[] }
        >()
        for (const h of holdings) {
          const key = h.accountId || "unassigned"
          const accountName = h.accountName || "未分配"
          const group = groups.get(key)
          if (group) group.holdings.push(h)
          else groups.set(key, { key, accountName, holdings: [h] })
        }
        return Array.from(groups.values())
      })()
    : []

  const renderHoldingRow = (h: HoldingWithAccount) => {
    const def = ASSET_DEFINITIONS[h.assetId]
    const isExpanded = expandedId === h.id
    const value = toDecimal(h.value)
    const cost = toDecimal(h.cost)
    const profit = value.minus(cost)
    const returnRate = cost.isPositive() ? profit.div(cost) : new Decimal(0)
    const profitColor = profit.isZero()
      ? "text-[#767E8F]"
      : getProfitColor(profit.isPositive(), colorScheme)
    const hasCost = Boolean(h.cost && !cost.isZero())
    const hasDividends = toDecimal(h.totalDividends || "0").isPositive()
    const hasActivity =
      (h.lots && h.lots.length > 0) || !value.isZero() || !cost.isZero() || hasDividends

    return (
      <React.Fragment key={h.id}>
        <tr
          className={cn(TABLE_ROW_CLASS, "group cursor-pointer")}
          onClick={() => setExpandedId(isExpanded ? null : h.id)}
        >
          <td className="px-6 py-4">
            <div className="flex items-center gap-2.5">
              {isExpanded ? (
                <ChevronDown className="h-3.5 w-3.5 shrink-0 text-[#767E8F]" />
              ) : (
                <ChevronRight className="h-3.5 w-3.5 shrink-0 text-[#BFC6D2] transition-colors group-hover:text-[#767E8F]" />
              )}
              <AssetIcon assetId={h.assetId} />
              <p className="whitespace-nowrap text-sm font-medium text-[#14161A]">{def.name}</p>
            </div>
          </td>
          <td className="px-6 py-4">
            {h.symbol ? (
              <div>
                <p className="flex items-center gap-2 font-mono text-sm font-medium text-[#14161A]">
                  {h.symbol}
                  {h.lots && h.lots.length > 0 && (
                    <span className={cn(BADGE_NEUTRAL, "font-sans text-[10px]")}>
                      {h.lots.length} 笔
                    </span>
                  )}
                </p>
                <div className="mt-1 flex items-center gap-1.5">
                  <p className="max-w-37.5 truncate text-[11px] text-[#767E8F]" title={h.name}>
                    {h.name}
                  </p>
                  <span className={BADGE_CURRENCY}>{h.currency || "CNY"}</span>
                </div>
              </div>
            ) : (
              <div className="flex items-center gap-2">
                <p className="text-sm font-medium text-[#14161A]">{h.name || "手工资产"}</p>
                {h.lots && h.lots.length > 0 && (
                  <span className={cn(BADGE_NEUTRAL, "text-[10px]")}>{h.lots.length} 笔</span>
                )}
                <span className={BADGE_CURRENCY}>{h.currency || "CNY"}</span>
              </div>
            )}
          </td>
          {!selectedAccount && (
            <td className="px-6 py-4">
              <span className={BADGE_NEUTRAL}>{h.accountName || "未分配"}</span>
            </td>
          )}
          <td className="px-6 py-4 text-right font-mono text-sm text-[#4B5262]">
            {toDecimal(h.shares).isPositive() ? (
              <div>
                <p>
                  {formatPrice(toDecimal(h.value).div(h.shares).toString(), h.currency || "CNY")}
                </p>
                <p className="text-[11px] text-[#9AA2B1]">× {formatShares(h.shares)}</p>
              </div>
            ) : (
              <span className="text-xs text-[#9AA2B1]">-</span>
            )}
          </td>
          <td className="px-6 py-4 text-right font-mono text-sm text-[#4B5262]">
            {hasCost || hasDividends ? (
              <div>
                <p>{hasCost ? formatCurrencyByCode(h.cost, h.currency || "CNY") : "-"}</p>
                {hasDividends && (
                  <p className="text-[11px] text-amber-700">
                    累计分红 {formatCurrencyByCode(h.totalDividends || "0", h.currency || "CNY")}
                  </p>
                )}
              </div>
            ) : (
              <span className="text-xs text-[#9AA2B1]">-</span>
            )}
          </td>
          <td className="px-6 py-4 text-right font-mono text-sm text-[#4B5262]">
            <div>
              <p className={cn("font-medium", profitColor)}>
                {profit.isPositive() ? "+" : ""}
                {formatCurrencyByCode(profit.toString(), h.currency || "CNY")}
              </p>
              {cost.isPositive() ? (
                <p className={cn("text-[11px]", profitColor)}>
                  {profit.isPositive() ? "+" : ""}
                  {formatPercent(returnRate.toNumber())}
                </p>
              ) : hasActivity ? (
                <p className="text-[11px] text-emerald-600">
                  已回本
                  {cost.isNegative()
                    ? ` · 净回收 ${formatCurrencyByCode(cost.abs().toString(), h.currency || "CNY")}`
                    : ""}
                </p>
              ) : (
                <p className="text-[11px] text-[#9AA2B1]">-</p>
              )}
            </div>
          </td>
          <td className="px-6 py-4 text-right font-mono text-sm font-semibold text-[#14161A]">
            {formatCurrencyByCode(h.value, h.currency || "CNY")}
          </td>
          <td
            className="whitespace-nowrap px-6 py-4 text-right"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="inline-flex items-center gap-0.5">
              <button
                type="button"
                onClick={() => setBuyingHolding(h)}
                className={cn(ACTION_PILL, "hover:bg-emerald-50 hover:text-emerald-700")}
              >
                买入
              </button>
              <button
                type="button"
                onClick={() => setSellingHolding(h)}
                className={cn(ACTION_PILL, "hover:bg-orange-50 hover:text-orange-700")}
              >
                卖出
              </button>
              <button
                type="button"
                onClick={() => setDeletingHolding(h)}
                className={ACTION_PILL_DANGER}
              >
                删除
              </button>
            </div>
          </td>
        </tr>
        {isExpanded && h.lots && h.lots.length > 0 && (
          <tr className="bg-[#FAFBFD]">
            <td colSpan={selectedAccount ? 7 : 8} className="px-6 py-4">
              <div className="rounded-xl border border-[#E6E9EF] bg-white p-4 text-xs">
                <div className="mb-2 text-xs font-semibold text-[#5A6272]">交易记录</div>
                <table className="w-full">
                  <thead>
                    <tr className="border-b border-[#EEF0F4] text-[11px] font-medium text-[#767E8F]">
                      <th className="pb-2 text-left">日期</th>
                      <th className="pb-2 text-right">类型</th>
                      <th className="pb-2 text-right">份额</th>
                      <th className="pb-2 text-right">成本价</th>
                      <th className="pb-2 text-right">成本</th>
                      <th className="pb-2 text-right">手续费</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[#F1F3F6]">
                    {h.lots.map((lot) => (
                      <tr key={lot.id}>
                        <td className="py-2 text-[#4B5262]">
                          {lot.date ? new Date(lot.date).toLocaleDateString() : "-"}
                        </td>
                        <td className="py-2 text-right">
                          <span className={lot.type === "sell" ? BADGE_SELL : BADGE_BUY}>
                            {lot.type === "sell" ? "卖出" : "买入"}
                          </span>
                        </td>
                        <td className="py-2 text-right font-mono text-[#4B5262]">
                          {formatShares(lot.shares)}
                        </td>
                        <td className="py-2 text-right font-mono text-[#4B5262]">
                          {lot.costPrice ? formatPrice(lot.costPrice, h.currency || "CNY") : "-"}
                        </td>
                        <td className="py-2 text-right font-mono text-[#14161A]">
                          {lot.cost ? formatCurrencyByCode(lot.cost, h.currency || "CNY") : "-"}
                        </td>
                        <td className="py-2 text-right font-mono text-[#767E8F]">
                          {lot.fee ? formatCurrencyByCode(lot.fee, h.currency || "CNY") : "-"}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </td>
          </tr>
        )}
      </React.Fragment>
    )
  }

  const colSpan = selectedAccount ? 7 : 8

  return (
    <div className="flex flex-col gap-5">
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-2.5">
          <h2 className="text-lg font-semibold tracking-tight text-[#14161A]">账户视图</h2>
          {selectedAccount && <span className={BADGE_NEUTRAL}>{selectedAccount.name}</span>}
        </div>
      </div>

      <div className={cn(CARD_CLASS, "flex flex-col overflow-hidden")}>
        <div className={cn(CARD_HEADER_CLASS, "flex-wrap")}>
          <div className="flex items-center gap-2.5">
            <h3 className={SECTION_TITLE_CLASS}>持仓明细</h3>
            {holdings && holdings.length > 0 && (
              <span className={BADGE_NEUTRAL}>{holdings.length} 项</span>
            )}
          </div>
          <button
            type="button"
            onClick={() => setIsAdding(!isAdding)}
            className={cn(isAdding ? BTN_SECONDARY : BTN_PRIMARY, "h-8 px-3.5 text-xs")}
          >
            {isAdding ? <X className="h-3.5 w-3.5" /> : <Plus className="h-3.5 w-3.5" />}
            {isAdding ? "取消" : "录入资产"}
          </button>
        </div>

        {isAdding && currentPortfolio && (
          <AddHoldingForm
            onAddHolding={handleAddHolding}
            onClose={() => setIsAdding(false)}
            accounts={accounts}
            accountId={selectedAccount?.id}
          />
        )}

        {holdings === null ? (
          <div className="flex flex-col items-center justify-center gap-2.5 p-12 text-[#767E8F]">
            <LoaderCircle className="h-5 w-5 animate-spin" />
            <p className="text-sm">正在加载持仓...</p>
          </div>
        ) : (
          <div className="grow overflow-x-auto">
            <table className="w-full text-left">
              <thead className={TABLE_HEAD_CLASS}>
                <tr>
                  <th className="px-6 py-3">资产大类</th>
                  <th className="px-6 py-3">代码/名称</th>
                  {!selectedAccount && <th className="px-6 py-3">账户</th>}
                  <th className="px-6 py-3 text-right">净值 & 份额</th>
                  <th className="px-6 py-3 text-right">净投入</th>
                  <th className="px-6 py-3 text-right">盈亏</th>
                  <th className="px-6 py-3 text-right">当前总市值</th>
                  <th className="px-6 py-3 text-right">操作</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#F1F3F6] bg-white text-[#14161A]">
                {holdings.length === 0 ? (
                  <tr>
                    <td colSpan={colSpan} className="px-6 py-14 text-center text-sm text-[#9AA2B1]">
                      暂无持仓数据，点击“录入资产”开始
                    </td>
                  </tr>
                ) : showGrouped ? (
                  accountGroups.map((group) => (
                    <React.Fragment key={group.key}>
                      <tr>
                        <td
                          colSpan={colSpan}
                          className="border-y border-[#EEF0F4] bg-[#FAFBFD] px-6 py-2.5"
                        >
                          <div className="flex items-center justify-between">
                            <span className="text-xs font-semibold text-[#14161A]">
                              {group.accountName}
                            </span>
                            <span className={BADGE_NEUTRAL}>{group.holdings.length} 个持仓</span>
                          </div>
                        </td>
                      </tr>
                      {group.holdings.map((h) => renderHoldingRow(h))}
                    </React.Fragment>
                  ))
                ) : (
                  holdings.map((h) => renderHoldingRow(h))
                )}
              </tbody>
            </table>
          </div>
        )}
      </div>

      {buyingHolding && currentPortfolio && buyingHolding.portfolioId && (
        <BuyModal
          portfolioId={buyingHolding.portfolioId}
          holding={buyingHolding}
          onConfirm={handleBuyConfirm}
          onClose={() => setBuyingHolding(null)}
          accounts={accounts}
          accountId={selectedAccount?.id}
        />
      )}
      {sellingHolding && currentPortfolio && sellingHolding.portfolioId && (
        <SellModal
          portfolioId={sellingHolding.portfolioId}
          holding={sellingHolding}
          displayCurrency={sellingHolding.currency || "CNY"}
          onConfirm={handleSellConfirm}
          onClose={() => setSellingHolding(null)}
          accounts={accounts}
        />
      )}
      {deletingHolding && deletingHolding.portfolioId && (
        <ConfirmDialog
          title="删除资产"
          message={`确定删除 ${deletingHolding.name || deletingHolding.symbol || "此资产"}？此操作不可撤销。`}
          onConfirm={async () => {
            try {
              await api.deleteHolding(deletingHolding.portfolioId!, deletingHolding.id)
              await loadHoldings()
              await onRefreshAvailableFunds()
              await onHoldingsChange?.()
            } catch (e) {
              console.error("Failed to delete holding", e)
              showToast(e instanceof Error ? e.message : "删除资产失败", "error")
            }
            setDeletingHolding(null)
          }}
          onCancel={() => setDeletingHolding(null)}
        />
      )}
    </div>
  )
}
