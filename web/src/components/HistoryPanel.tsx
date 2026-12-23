import React, { useState } from "react"
import { format } from "date-fns"
import { ChevronDown, ChevronRight } from "lucide-react"
import { ASSET_DEFINITIONS, PortfolioRecord, ColorScheme } from "../types"
import {
  cn,
  formatCurrencyByCode,
  formatPrice,
  formatPercent,
  getProfitColor,
  toDecimal,
} from "../utils"
import ConfirmDialog from "./ConfirmDialog"
import { useToast } from "./toast-context"
import {
  ACTION_PILL_DANGER,
  BADGE_NEUTRAL,
  CARD_CLASS,
  CARD_HEADER_CLASS,
  SECTION_TITLE_CLASS,
  TABLE_HEAD_CLASS,
  TABLE_ROW_CLASS,
} from "./ui/styles"

interface HistoryPanelProps {
  history: PortfolioRecord[]
  onDeleteRecord: (id: string) => void | Promise<void>
  colorScheme: ColorScheme
  displayCurrency: string
}

export default function HistoryPanel({
  history,
  onDeleteRecord,
  colorScheme,
  displayCurrency,
}: HistoryPanelProps) {
  const { showToast } = useToast()
  const [deletingRecord, setDeletingRecord] = useState<PortfolioRecord | null>(null)
  const [expandedId, setExpandedId] = useState<string | null>(null)

  if (history.length === 0) {
    return null
  }

  return (
    <div className={cn(CARD_CLASS, "flex flex-col overflow-hidden")}>
      <div className={CARD_HEADER_CLASS}>
        <div className="flex items-center gap-2.5">
          <h3 className={SECTION_TITLE_CLASS}>历史快照与盈亏记录</h3>
          <span className={BADGE_NEUTRAL}>{history.length} 条记录</span>
        </div>
      </div>

      <div className="grow overflow-x-auto">
        <table className="w-full text-left">
          <thead className={TABLE_HEAD_CLASS}>
            <tr>
              <th className="px-6 py-3">日期</th>
              <th className="px-6 py-3">总价值</th>
              <th className="px-6 py-3">净投入</th>
              <th className="px-6 py-3">累计盈亏</th>
              <th className="px-6 py-3">股票</th>
              <th className="px-6 py-3">债券</th>
              <th className="px-6 py-3">商品</th>
              <th className="px-6 py-3">现金</th>
              <th className="px-6 py-3 text-right">操作</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[#F1F3F6] bg-white text-[#14161A]">
            {history.map((record) => {
              const recordCurrency = record.currency || displayCurrency
              const principal = record.principal
              const profit = toDecimal(record.total).minus(principal)
              const returnRate = toDecimal(principal).isPositive()
                ? profit.div(principal).toNumber()
                : 0
              const isPositive = !profit.isNegative()
              const isExpanded = expandedId === record.id

              return (
                <React.Fragment key={record.id}>
                  <tr
                    className={cn(TABLE_ROW_CLASS, "cursor-pointer")}
                    onClick={() => setExpandedId(isExpanded ? null : record.id)}
                  >
                    <td className="whitespace-nowrap px-6 py-3.5 text-sm font-medium text-[#5A6272]">
                      <span className="inline-flex items-center gap-1.5">
                        {isExpanded ? (
                          <ChevronDown className="h-3.5 w-3.5 text-[#9AA2B1]" />
                        ) : (
                          <ChevronRight className="h-3.5 w-3.5 text-[#9AA2B1]" />
                        )}
                        <span className="font-mono">
                          {format(new Date(record.timestamp), "MM/dd, HH:mm")}
                        </span>
                      </span>
                    </td>
                    <td className="px-6 py-3.5 font-mono text-sm font-semibold text-[#14161A]">
                      {formatCurrencyByCode(record.total, recordCurrency)}
                    </td>
                    <td className="px-6 py-3.5 font-mono text-sm text-[#4B5262]">
                      {toDecimal(principal).isPositive()
                        ? formatCurrencyByCode(principal, recordCurrency)
                        : "-"}
                    </td>
                    <td className="px-6 py-3.5 font-mono text-sm">
                      {toDecimal(principal).isPositive() ? (
                        <div className={getProfitColor(isPositive, colorScheme)}>
                          <p className="font-medium">
                            {isPositive ? "+" : ""}
                            {formatCurrencyByCode(profit.toString(), recordCurrency)}
                          </p>
                          <p className="text-[11px] opacity-85">
                            {isPositive ? "+" : ""}
                            {formatPercent(returnRate)}
                          </p>
                        </div>
                      ) : (
                        <span className="text-[#9AA2B1]">-</span>
                      )}
                    </td>
                    <td className="px-6 py-3.5 font-mono text-xs text-[#767E8F]">
                      {formatCurrencyByCode(record.assets.stocks || 0, recordCurrency)}
                    </td>
                    <td className="px-6 py-3.5 font-mono text-xs text-[#767E8F]">
                      {formatCurrencyByCode(record.assets.bonds || 0, recordCurrency)}
                    </td>
                    <td className="px-6 py-3.5 font-mono text-xs text-[#767E8F]">
                      {formatCurrencyByCode(record.assets.commodities || 0, recordCurrency)}
                    </td>
                    <td className="px-6 py-3.5 font-mono text-xs text-[#767E8F]">
                      {formatCurrencyByCode(record.assets.cash || 0, recordCurrency)}
                    </td>
                    <td className="px-6 py-3.5 text-right">
                      <button
                        type="button"
                        onClick={(e) => {
                          e.stopPropagation()
                          setDeletingRecord(record)
                        }}
                        className={ACTION_PILL_DANGER}
                        title="删除记录"
                      >
                        删除
                      </button>
                    </td>
                  </tr>
                  {isExpanded && record.holdings.length > 0 && (
                    <tr className="bg-[#FAFBFD]">
                      <td colSpan={9} className="px-6 py-4">
                        <div className="rounded-xl border border-[#E6E9EF] bg-white p-4">
                          <h5 className="mb-2.5 text-xs font-semibold text-[#5A6272]">持仓明细</h5>
                          <table className="w-full text-xs">
                            <thead>
                              <tr className="border-b border-[#EEF0F4] text-[11px] font-medium text-[#767E8F]">
                                <th className="pb-2 text-left">代码</th>
                                <th className="pb-2 text-left">名称</th>
                                <th className="pb-2 text-left">类别</th>
                                <th className="pb-2 text-right">持仓</th>
                                <th className="pb-2 text-right">价格</th>
                                <th className="pb-2 text-right">市值</th>
                                <th className="pb-2 text-right">成本</th>
                                <th className="pb-2 text-right">盈亏</th>
                              </tr>
                            </thead>
                            <tbody className="divide-y divide-[#F1F3F6] font-mono">
                              {record.holdings.map((h, i) => {
                                const pnl = toDecimal(h.value).minus(h.cost)
                                return (
                                  <tr key={i}>
                                    <td className="py-2 text-[#14161A]">{h.symbol || "-"}</td>
                                    <td className="py-2 font-sans text-[#5A6272]">{h.name}</td>
                                    <td className="py-2 font-sans text-[#767E8F]">
                                      {ASSET_DEFINITIONS[h.assetId]?.name || h.assetId}
                                    </td>
                                    <td className="py-2 text-right text-[#4B5262]">
                                      {toDecimal(h.shares).toFixed(2)}
                                    </td>
                                    <td className="py-2 text-right text-[#4B5262]">
                                      {formatPrice(h.price, h.currency || "CNY")}
                                    </td>
                                    <td className="py-2 text-right font-medium text-[#14161A]">
                                      {formatCurrencyByCode(h.value, h.currency || "CNY")}
                                    </td>
                                    <td className="py-2 text-right text-[#5A6272]">
                                      {formatCurrencyByCode(h.cost, h.currency || "CNY")}
                                    </td>
                                    <td
                                      className={cn(
                                        "py-2 text-right font-medium",
                                        getProfitColor(!pnl.isNegative(), colorScheme)
                                      )}
                                    >
                                      {!pnl.isNegative() ? "+" : ""}
                                      {formatCurrencyByCode(pnl.toString(), h.currency || "CNY")}
                                    </td>
                                  </tr>
                                )
                              })}
                            </tbody>
                          </table>
                        </div>
                      </td>
                    </tr>
                  )}
                </React.Fragment>
              )
            })}
          </tbody>
        </table>
      </div>

      {deletingRecord && (
        <ConfirmDialog
          title="删除记录"
          message={`确定删除 ${format(new Date(deletingRecord.timestamp), "MM/dd HH:mm")} 的快照记录？此操作不可撤销。`}
          onConfirm={async () => {
            try {
              await onDeleteRecord(deletingRecord.id)
            } catch (e) {
              showToast(e instanceof Error ? e.message : "删除记录失败", "error")
            }
            setDeletingRecord(null)
          }}
          onCancel={() => setDeletingRecord(null)}
        />
      )}
    </div>
  )
}
