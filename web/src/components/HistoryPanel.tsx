import React, { useState } from "react"
import { format } from "date-fns"
import { PortfolioRecord, ColorScheme } from "../types"
import {
  formatCurrencyByCode,
  formatPrice,
  formatPercent,
  getProfitColor,
  toDecimal,
} from "../utils"
import ConfirmDialog from "./ConfirmDialog"
import { useToast } from "./toast-context"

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
    <div className="bg-white rounded-2xl border border-[#E9ECEF] shadow-sm flex flex-col overflow-hidden">
      <div className="p-6 border-b border-[#F1F3F5]">
        <h3 className="text-lg font-medium text-[#1A1A1A]">历史快照与盈亏记录</h3>
      </div>

      <div className="grow overflow-x-auto">
        <table className="w-full text-left">
          <thead className="text-[10px] uppercase tracking-widest text-[#ADB5BD] border-b border-[#F1F3F5] bg-white">
            <tr>
              <th className="px-6 py-4 font-bold">日期</th>
              <th className="px-6 py-4 font-bold">总价值</th>
              <th className="px-6 py-4 font-bold">净投入</th>
              <th className="px-6 py-4 font-bold">累计盈亏</th>
              <th className="px-6 py-4 font-bold">股票</th>
              <th className="px-6 py-4 font-bold">债券</th>
              <th className="px-6 py-4 font-bold">商品</th>
              <th className="px-6 py-4 font-bold">现金</th>
              <th className="px-6 py-4 font-bold text-right">操作</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[#F8F9FA] bg-white text-[#1A1A1A]">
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
                    className="hover:bg-[#F8F9FA] transition-colors cursor-pointer"
                    onClick={() => setExpandedId(isExpanded ? null : record.id)}
                  >
                    <td className="px-6 py-4 whitespace-nowrap text-sm font-medium text-[#6C757D]">
                      <span className="mr-1 inline-block w-3 text-center text-[10px]">
                        {isExpanded ? "▾" : "▸"}
                      </span>
                      {format(new Date(record.timestamp), "MM/dd, HH:mm")}
                    </td>
                    <td className="px-6 py-4 font-mono text-sm font-medium">
                      {formatCurrencyByCode(record.total, recordCurrency)}
                    </td>
                    <td className="px-6 py-4 font-mono text-sm text-[#495057]">
                      {toDecimal(principal).isPositive()
                        ? formatCurrencyByCode(principal, recordCurrency)
                        : "-"}
                    </td>
                    <td className="px-6 py-4 font-mono text-sm">
                      {toDecimal(principal).isPositive() ? (
                        <span className={getProfitColor(isPositive, colorScheme)}>
                          {isPositive ? "+" : ""}
                          {formatCurrencyByCode(profit.toString(), recordCurrency)}
                          <br />
                          <span className="text-[10px] opacity-80">
                            {isPositive ? "+" : ""}
                            {formatPercent(returnRate)}
                          </span>
                        </span>
                      ) : (
                        <span className="text-[#ADB5BD]">-</span>
                      )}
                    </td>
                    <td className="px-6 py-4 text-xs font-mono text-[#ADB5BD]">
                      {formatCurrencyByCode(record.assets.stocks || 0, recordCurrency)}
                    </td>
                    <td className="px-6 py-4 text-xs font-mono text-[#ADB5BD]">
                      {formatCurrencyByCode(record.assets.bonds || 0, recordCurrency)}
                    </td>
                    <td className="px-6 py-4 text-xs font-mono text-[#ADB5BD]">
                      {formatCurrencyByCode(record.assets.commodities || 0, recordCurrency)}
                    </td>
                    <td className="px-6 py-4 text-xs font-mono text-[#ADB5BD]">
                      {formatCurrencyByCode(record.assets.cash || 0, recordCurrency)}
                    </td>
                    <td className="px-6 py-4 text-right">
                      <button
                        onClick={(e) => {
                          e.stopPropagation()
                          setDeletingRecord(record)
                        }}
                        className="text-[10px] uppercase tracking-wider text-[#ADB5BD] hover:text-orange-500 font-bold transition-colors"
                        title="删除记录"
                      >
                        Del
                      </button>
                    </td>
                  </tr>
                  {isExpanded && record.holdings.length > 0 && (
                    <tr className="bg-[#F8F9FA]">
                      <td colSpan={9} className="px-6 py-4">
                        <div className="pl-12 border-l-2 border-[#DEE2E6] ml-4">
                          <h5 className="text-[10px] uppercase tracking-widest text-[#ADB5BD] font-bold mb-2">
                            持仓明细
                          </h5>
                          <table className="w-full text-xs">
                            <thead>
                              <tr className="text-[10px] uppercase tracking-widest text-[#ADB5BD]">
                                <th className="text-left pb-1">代码</th>
                                <th className="text-left pb-1">名称</th>
                                <th className="text-left pb-1">类别</th>
                                <th className="text-right pb-1">持仓</th>
                                <th className="text-right pb-1">价格</th>
                                <th className="text-right pb-1">市值</th>
                                <th className="text-right pb-1">成本</th>
                                <th className="text-right pb-1">盈亏</th>
                              </tr>
                            </thead>
                            <tbody className="font-mono">
                              {record.holdings.map((h, i) => {
                                const pnl = toDecimal(h.value).minus(h.cost)
                                return (
                                  <tr key={i} className="border-b border-[#E9ECEF] last:border-0">
                                    <td className="py-1.5">{h.symbol || "-"}</td>
                                    <td className="py-1.5 text-[#6C757D]">{h.name}</td>
                                    <td className="py-1.5 text-[#6C757D]">{h.assetId}</td>
                                    <td className="py-1.5 text-right">
                                      {toDecimal(h.shares).toFixed(2)}
                                    </td>
                                    <td className="py-1.5 text-right">
                                      {formatPrice(h.price, h.currency || "CNY")}
                                    </td>
                                    <td className="py-1.5 text-right">
                                      {formatCurrencyByCode(h.value, h.currency || "CNY")}
                                    </td>
                                    <td className="py-1.5 text-right">
                                      {formatCurrencyByCode(h.cost, h.currency || "CNY")}
                                    </td>
                                    <td
                                      className={`py-1.5 text-right ${getProfitColor(!pnl.isNegative(), colorScheme)}`}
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
