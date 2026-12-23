import React, { useState, useCallback, useEffect } from "react"
import {
  Account,
  ASSET_DEFINITIONS,
  Dividend,
  Holding,
  HoldingLot,
  MergedHolding,
  ColorScheme,
} from "../types"
import AssetIcon from "./AssetIcon"
import {
  formatCurrencyByCode,
  formatPrice,
  formatShares,
  formatPercent,
  getProfitColor,
  localDateInputToISOString,
  toDecimal,
  toLocalDateInputValue,
} from "../utils"
import * as api from "../api"
import AddHoldingForm from "./AddHoldingForm"
import BuyModal from "./BuyModal"
import SellModal from "./SellModal"
import DividendModal from "./DividendModal"
import ConfirmDialog from "./ConfirmDialog"
import { useToast } from "./toast-context"

function parseNonNegativeDecimal(value: string) {
  const trimmed = value.trim()
  if (!trimmed) return null
  try {
    const parsed = toDecimal(trimmed)
    return parsed.isFinite() && !parsed.isNaN() && !parsed.isNegative() ? parsed : null
  } catch {
    return null
  }
}

interface HoldingsManagerProps {
  portfolioId: string
  holdings: MergedHolding[]
  setHoldings: React.Dispatch<React.SetStateAction<MergedHolding[]>>
  total: string
  onAddHolding: (holding: Omit<Holding, "id">) => Promise<void>
  onUpdateHolding: (id: string, updates: Partial<Holding>) => void | Promise<void>
  onRemoveHolding: (id: string) => void | Promise<void>
  onSaveRecord: () => void | Promise<void>
  colorScheme: ColorScheme
  displayCurrency: string
  onRefreshAvailableFunds: () => Promise<void>
  onSyncComplete: (status: { lastSyncAt: string; lastSyncErr?: string; syncing: boolean }) => void
  accounts?: Account[]
}

function getHoldingIds(h: MergedHolding): string[] {
  return h.accounts && h.accounts.length > 0 ? h.accounts.map((a) => a.holdingId) : [h.id]
}

export default function HoldingsManager({
  portfolioId,
  holdings,
  setHoldings,
  total: _total,
  onAddHolding,
  onUpdateHolding,
  onRemoveHolding,
  onSaveRecord,
  colorScheme,
  displayCurrency,
  onRefreshAvailableFunds,
  onSyncComplete,
  accounts = [],
}: HoldingsManagerProps) {
  const { showToast } = useToast()
  const [isAdding, setIsAdding] = useState(false)
  const [syncing, setSyncing] = useState(false)
  const [expandedId, setExpandedId] = useState<string | null>(null)
  const [collapsedAccounts, setCollapsedAccounts] = useState<Set<string>>(new Set())
  const [editingValueId, setEditingValueId] = useState<string | null>(null)
  const [editingValueHoldingId, setEditingValueHoldingId] = useState<string | null>(null)
  const [tempEditValue, setTempEditValue] = useState("")
  const [editingLotId, setEditingLotId] = useState<string | null>(null)
  const [editingLotCost, setEditingLotCost] = useState("")
  const [editingLotValue, setEditingLotValue] = useState("")
  const [editingLotFee, setEditingLotFee] = useState("")
  const [editingLotShares, setEditingLotShares] = useState("")
  const [editingLotCostPrice, setEditingLotCostPrice] = useState("")
  const [editingLotDate, setEditingLotDate] = useState("")
  const [sellingHolding, setSellingHolding] = useState<MergedHolding | null>(null)
  const [buyingHolding, setBuyingHolding] = useState<MergedHolding | null>(null)
  const [deletingHolding, setDeletingHolding] = useState<MergedHolding | null>(null)
  const [dividendHolding, setDividendHolding] = useState<MergedHolding | null>(null)
  const [expandedDividends, setExpandedDividends] = useState<Dividend[]>([])
  const [editingDividend, setEditingDividend] = useState<Dividend | null>(null)
  const [deletingDividend, setDeletingDividend] = useState<Dividend | null>(null)
  const [deletingLot, setDeletingLot] = useState<{
    holdingId: string
    holding: Holding
    lotId: string
  } | null>(null)

  const expandedHolding = holdings.find((item) => item.id === expandedId)
  const expandedHoldingIdsKey = expandedHolding ? getHoldingIds(expandedHolding).join(",") : ""

  const fetchMergedDividends = useCallback(async (pid: string, ids: string[]) => {
    const lists = await Promise.all(ids.map((hid) => api.fetchDividends(pid, hid)))
    return lists
      .flat()
      .sort((a, b) => new Date(b.paymentDate).getTime() - new Date(a.paymentDate).getTime())
  }, [])

  useEffect(() => {
    if (!expandedId || !expandedHoldingIdsKey) return
    let cancelled = false
    const ids = expandedHoldingIdsKey.split(",")
    fetchMergedDividends(portfolioId, ids)
      .then((data) => {
        if (!cancelled) setExpandedDividends(data)
      })
      .catch(() => {
        if (!cancelled) setExpandedDividends([])
      })
    return () => {
      cancelled = true
    }
  }, [expandedId, expandedHoldingIdsKey, portfolioId, fetchMergedDividends])

  const computeCost = useCallback((costPriceStr: string, sharesStr: string) => {
    try {
      const p = toDecimal(costPriceStr)
      const s = toDecimal(sharesStr)
      return p.times(s).toString()
    } catch {
      return "0"
    }
  }, [])

  const syncAllPrices = useCallback(async () => {
    setSyncing(true)
    try {
      const status = await api.triggerSync(portfolioId)
      onSyncComplete(status)
      const freshHoldings = await api.fetchHoldings(portfolioId)
      setHoldings(freshHoldings)
    } catch (e) {
      showToast(e instanceof Error ? e.message : "同步价格失败", "error")
    } finally {
      setSyncing(false)
    }
  }, [onSyncComplete, setHoldings, portfolioId, showToast])

  const saveEditLot = useCallback(
    async (
      targetHoldingId: string,
      _h: Holding,
      lotId: string,
      updatedFields: Partial<HoldingLot>
    ): Promise<boolean> => {
      try {
        await api.updateLot(portfolioId, targetHoldingId, lotId, updatedFields)
        const freshHoldings = await api.fetchHoldings(portfolioId)
        setHoldings(freshHoldings)
        await onRefreshAvailableFunds()
        setEditingLotId(null)
        setEditingLotDate("")
        return true
      } catch (e) {
        showToast(e instanceof Error ? e.message : "更新交易记录失败", "error")
        return false
      }
    },
    [portfolioId, setHoldings, onRefreshAvailableFunds, showToast]
  )

  const deleteEditLot = useCallback(
    async (targetHoldingId: string, _h: Holding, lotId: string) => {
      try {
        await api.deleteLot(portfolioId, targetHoldingId, lotId)
        const freshHoldings = await api.fetchHoldings(portfolioId)
        setHoldings(freshHoldings)
        setEditingLotId(null)
        setEditingLotDate("")
        await onRefreshAvailableFunds()
      } catch (e) {
        showToast(e instanceof Error ? e.message : "删除交易记录失败", "error")
      }
    },
    [portfolioId, setHoldings, onRefreshAvailableFunds, showToast]
  )

  const handleSellConfirm = useCallback(async () => {
    try {
      const freshHoldings = await api.fetchHoldings(portfolioId)
      setHoldings(freshHoldings)
    } catch (e) {
      showToast(e instanceof Error ? e.message : "刷新持仓失败", "error")
    }
    await onRefreshAvailableFunds()
  }, [portfolioId, setHoldings, onRefreshAvailableFunds, showToast])

  const handleBuyConfirm = useCallback(async () => {
    try {
      const freshHoldings = await api.fetchHoldings(portfolioId)
      setHoldings(freshHoldings)
    } catch (e) {
      showToast(e instanceof Error ? e.message : "刷新持仓失败", "error")
    }
    await onRefreshAvailableFunds()
  }, [portfolioId, setHoldings, onRefreshAvailableFunds, showToast])

  const handleDividendConfirm = useCallback(
    async (savedDividend: Dividend) => {
      if (expandedHoldingIdsKey.split(",").includes(savedDividend.holdingId)) {
        setExpandedDividends((current) =>
          [savedDividend, ...current.filter((item) => item.id !== savedDividend.id)].sort(
            (a, b) => new Date(b.paymentDate).getTime() - new Date(a.paymentDate).getTime()
          )
        )
      }
      try {
        const freshHoldings = await api.fetchHoldings(portfolioId)
        setHoldings(freshHoldings)
      } catch (e) {
        showToast(e instanceof Error ? e.message : "刷新持仓失败", "error")
      }
      await onRefreshAvailableFunds()
    },
    [expandedHoldingIdsKey, portfolioId, setHoldings, onRefreshAvailableFunds, showToast]
  )

  // Pre-compute lot groups for each holding (for merged view)
  const lotGroupsByHolding = new Map<
    string,
    { name: string; lots: HoldingLot[]; holdingId: string }[]
  >()
  for (const h of holdings) {
    const accs = ("accounts" in h ? (h as MergedHolding).accounts : null) || []
    if (accs.length > 1) {
      lotGroupsByHolding.set(
        h.id,
        accs.map((acc) => ({
          name: acc.accountName || "未分配",
          lots: acc.lots || [],
          holdingId: acc.holdingId,
        }))
      )
    } else {
      lotGroupsByHolding.set(h.id, [
        { name: accs[0]?.accountName || "未分配", lots: h.lots || [], holdingId: h.id },
      ])
    }
  }

  const renderLot = (h: MergedHolding, lot: HoldingLot, holdingId: string) => {
    const isEditing = editingLotId === lot.id
    const isSell = lot.type === "sell"
    if (isEditing) {
      return (
        <div
          key={lot.id}
          className="bg-[#F8F9FA] -mx-2 px-4 py-3 rounded-lg border-b border-[#E9ECEF]"
        >
          <div className="flex flex-wrap items-end gap-3">
            <div className="flex flex-col gap-1">
              <label className="text-[10px] uppercase tracking-widest text-[#ADB5BD] font-bold">
                日期
              </label>
              <input
                type="date"
                value={editingLotDate}
                onChange={(e) => setEditingLotDate(e.target.value)}
                className="px-3 py-2 border border-[#E9ECEF] rounded-lg text-sm bg-white focus:outline-none focus:border-[#1A1A1A]"
              />
            </div>
            {h.symbol && (
              <>
                <div className="flex flex-col gap-1">
                  <label className="text-[10px] uppercase tracking-widest text-[#ADB5BD] font-bold">
                    单价
                  </label>
                  <input
                    type="number"
                    placeholder="0"
                    value={editingLotCostPrice}
                    onChange={(e) => {
                      setEditingLotCostPrice(e.target.value)
                      const nextAmount = computeCost(e.target.value, editingLotShares)
                      if (isSell) setEditingLotValue(nextAmount)
                      else setEditingLotCost(nextAmount)
                    }}
                    className="w-24 px-3 py-2 border border-[#E9ECEF] rounded-lg text-sm bg-white focus:outline-none focus:border-[#1A1A1A] font-mono"
                  />
                </div>
                <div className="flex flex-col gap-1">
                  <label className="text-[10px] uppercase tracking-widest text-[#ADB5BD] font-bold">
                    数量
                  </label>
                  <input
                    type="number"
                    placeholder="0"
                    value={editingLotShares}
                    onChange={(e) => {
                      setEditingLotShares(e.target.value)
                      const nextAmount = computeCost(editingLotCostPrice, e.target.value)
                      if (isSell) setEditingLotValue(nextAmount)
                      else setEditingLotCost(nextAmount)
                    }}
                    className="w-20 px-3 py-2 border border-[#E9ECEF] rounded-lg text-sm bg-white focus:outline-none focus:border-[#1A1A1A] font-mono"
                  />
                </div>
              </>
            )}
            {h.symbol ? (
              <div className="flex flex-col gap-1">
                <label className="text-[10px] uppercase tracking-widest text-[#ADB5BD] font-bold">
                  {isSell ? "卖出金额" : "成本"}
                </label>
                <input
                  type="number"
                  placeholder="0"
                  value={isSell ? editingLotValue : editingLotCost}
                  readOnly
                  className="w-24 px-3 py-2 border border-[#E9ECEF] rounded-lg text-sm font-mono bg-gray-100 text-[#6C757D] cursor-not-allowed"
                />
              </div>
            ) : (
              <>
                <div className="flex flex-col gap-1">
                  <label className="text-[10px] uppercase tracking-widest text-[#ADB5BD] font-bold">
                    成本
                  </label>
                  <input
                    type="number"
                    placeholder="0"
                    value={editingLotCost}
                    onChange={(e) => setEditingLotCost(e.target.value)}
                    className="w-24 px-3 py-2 border border-[#E9ECEF] rounded-lg text-sm bg-white font-mono focus:outline-none focus:border-[#1A1A1A]"
                  />
                </div>
                <div className="flex flex-col gap-1">
                  <label className="text-[10px] uppercase tracking-widest text-[#ADB5BD] font-bold">
                    当前价值
                  </label>
                  <input
                    type="number"
                    placeholder="0"
                    value={editingLotValue}
                    onChange={(e) => setEditingLotValue(e.target.value)}
                    className="w-24 px-3 py-2 border border-[#E9ECEF] rounded-lg text-sm bg-white font-mono focus:outline-none focus:border-[#1A1A1A]"
                  />
                </div>
              </>
            )}
            <div className="flex flex-col gap-1">
              <label className="text-[10px] uppercase tracking-widest text-[#ADB5BD] font-bold">
                手续费
              </label>
              <input
                type="number"
                placeholder="0"
                value={editingLotFee}
                onChange={(e) => setEditingLotFee(e.target.value)}
                className="w-20 px-3 py-2 border border-[#E9ECEF] rounded-lg text-sm bg-white font-mono focus:outline-none focus:border-[#1A1A1A]"
              />
            </div>
            <div className="flex gap-2 shrink-0 pb-0.5">
              <button
                onClick={() => {
                  const feeStr = editingLotFee.trim() === "" ? "0" : editingLotFee.trim()
                  const feeDec = parseNonNegativeDecimal(feeStr)
                  if (!feeDec) {
                    showToast("请输入有效的非负手续费", "error")
                    return
                  }
                  if (h.symbol) {
                    const priceDec = parseNonNegativeDecimal(editingLotCostPrice)
                    const sharesDec = parseNonNegativeDecimal(editingLotShares)
                    const amountDec = parseNonNegativeDecimal(
                      isSell ? editingLotValue : editingLotCost
                    )
                    if (!priceDec || !sharesDec || !sharesDec.isPositive() || !amountDec) {
                      showToast("请输入有效的单价、数量和金额", "error")
                      return
                    }
                    if (isSell && feeDec.isPositive() && !feeDec.lt(amountDec)) {
                      showToast("手续费必须小于卖出金额", "error")
                      return
                    }
                  } else {
                    const sharesDec = parseNonNegativeDecimal(
                      editingLotShares.trim() === "" ? "0" : editingLotShares
                    )
                    const costDec = parseNonNegativeDecimal(editingLotCost)
                    const valueDec = parseNonNegativeDecimal(editingLotValue)
                    if (!sharesDec || !costDec || !valueDec) {
                      showToast("请输入有效的数量、成本和当前价值", "error")
                      return
                    }
                    if (isSell && feeDec.isPositive() && !feeDec.lt(valueDec)) {
                      showToast("手续费必须小于卖出金额", "error")
                      return
                    }
                  }
                  void saveEditLot(holdingId, h, lot.id, {
                    date: editingLotDate ? localDateInputToISOString(editingLotDate) : lot.date,
                    costPrice: h.symbol ? editingLotCostPrice : undefined,
                    shares: editingLotShares.trim() === "" ? "0" : editingLotShares.trim(),
                    cost: h.symbol && isSell ? undefined : editingLotCost,
                    valueAdded: !h.symbol || isSell ? editingLotValue : undefined,
                    fee: feeStr,
                  })
                }}
                className="text-xs bg-[#1A1A1A] text-white px-4 py-2 rounded-full hover:opacity-90 transition-opacity"
              >
                保存
              </button>
              <button
                onClick={() => {
                  setEditingLotId(null)
                  setEditingLotDate("")
                }}
                className="text-xs bg-[#F8F9FA] border border-[#DEE2E6] text-[#1A1A1A] px-4 py-2 rounded-full hover:bg-gray-50 font-medium transition-colors"
              >
                取消
              </button>
            </div>
          </div>
        </div>
      )
    }

    const isDividendReinvest = lot.source === "dividend_reinvest"
    return (
      <div
        key={lot.id}
        className="flex justify-between items-center text-xs font-mono border-b border-[#F1F3F5] last:border-0 pb-2 last:pb-0"
      >
        <span className="flex items-center gap-2">
          {isDividendReinvest ? (
            <span className="text-[9px] bg-yellow-50 text-yellow-700 px-1.5 py-0.5 rounded">
              分红再投资
            </span>
          ) : lot.type === "sell" ? (
            <span className="text-[9px] bg-orange-50 text-orange-500 px-1.5 py-0.5 rounded">
              卖出
            </span>
          ) : (
            <span className="text-[9px] bg-blue-50 text-blue-500 px-1.5 py-0.5 rounded">买入</span>
          )}
          <span className="text-[#6C757D]">{new Date(lot.date).toLocaleDateString()}</span>
        </span>
        <div className="flex items-center gap-4 text-right shrink-0">
          {h.symbol ? (
            <>
              <span className="w-28 text-right">
                <span className="text-[#ADB5BD]">单价 </span>
                {formatPrice(lot.costPrice || 0, h.currency || "CNY")}
              </span>
              <span className="w-20 text-right">
                <span className="text-[#ADB5BD]">× </span>
                {formatShares(lot.shares)}
              </span>
            </>
          ) : (
            <>
              <span className="w-20 text-right">
                <span className="text-[#ADB5BD]">数量 </span>
                {formatShares(lot.shares)}份
              </span>
              <span className="w-28 text-right">
                <span className="text-[#ADB5BD]">成本 </span>
                {formatCurrencyByCode(lot.cost || 0, h.currency || "CNY")}
              </span>
              <span className="w-28 text-right">
                <span className="text-[#ADB5BD]">价值 </span>
                {formatCurrencyByCode(lot.valueAdded || 0, h.currency || "CNY")}
              </span>
            </>
          )}
          {toDecimal(lot.fee).isPositive() && (
            <span className="w-20 text-[10px] text-[#ADB5BD] text-right">
              手续费 {formatCurrencyByCode(lot.fee || 0, h.currency || "CNY")}
            </span>
          )}
          <div className="flex gap-2 shrink-0">
            {isDividendReinvest ? (
              <span className="text-[10px] text-[#ADB5BD] whitespace-nowrap">分红记录管理</span>
            ) : (
              <>
                <button
                  onClick={() => {
                    setEditingLotId(lot.id)
                    setEditingLotDate(lot.date ? toLocalDateInputValue(lot.date) : "")
                    setEditingLotCost(String(lot.cost ?? 0))
                    setEditingLotValue(String(lot.valueAdded ?? lot.cost ?? 0))
                    setEditingLotFee(String(lot.fee || 0))
                    setEditingLotShares(String(lot.shares))
                    setEditingLotCostPrice(String(lot.costPrice || 0))
                  }}
                  className="text-[10px] text-[#ADB5BD] hover:text-[#495057] transition-colors whitespace-nowrap"
                >
                  编辑
                </button>
                <button
                  onClick={() => setDeletingLot({ holdingId, holding: h, lotId: lot.id })}
                  className="text-[10px] text-[#ADB5BD] hover:text-[#495057] transition-colors whitespace-nowrap"
                >
                  删除
                </button>
              </>
            )}
          </div>
        </div>
      </div>
    )
  }

  return (
    <div className="bg-white rounded-2xl border border-[#E9ECEF] shadow-sm flex flex-col overflow-hidden">
      <div className="p-6 border-b border-[#F1F3F5] flex justify-between items-center bg-white flex-wrap gap-4">
        <h3 className="text-lg font-medium text-[#1A1A1A]">资产明细</h3>
        <div className="flex gap-2">
          <button
            onClick={syncAllPrices}
            disabled={syncing}
            className="text-xs bg-[#F8F9FA] border border-[#DEE2E6] text-[#1A1A1A] px-4 py-2 rounded-full hover:bg-gray-50 font-medium transition-colors disabled:opacity-50"
          >
            {syncing ? "同步中..." : "同步价格"}
          </button>
          <button
            onClick={async () => {
              try {
                await onSaveRecord()
              } catch (e) {
                showToast(e instanceof Error ? e.message : "保存记录失败", "error")
              }
            }}
            className="text-xs bg-[#F8F9FA] border border-[#DEE2E6] text-[#1A1A1A] px-4 py-2 rounded-full hover:bg-gray-50 font-medium transition-colors"
          >
            保存记录
          </button>
          <button
            onClick={() => setIsAdding(!isAdding)}
            className="text-xs bg-[#1A1A1A] text-white px-4 py-2 rounded-full hover:opacity-90 transition-opacity"
          >
            {isAdding ? "取消" : "+ 录入资产"}
          </button>
        </div>
      </div>

      {isAdding && (
        <AddHoldingForm
          onAddHolding={onAddHolding}
          onClose={() => setIsAdding(false)}
          accounts={accounts}
        />
      )}

      <div className="grow overflow-x-auto">
        <table className="w-full text-left">
          <thead className="text-[10px] uppercase tracking-widest text-[#ADB5BD] border-b border-[#F1F3F5] bg-white">
            <tr>
              <th className="px-6 py-4 font-bold">资产大类</th>
              <th className="px-6 py-4 font-bold">代码/名称</th>
              <th className="px-6 py-4 font-bold text-right">净值 & 份额</th>
              <th className="px-6 py-4 font-bold text-right">净投入</th>
              <th className="px-6 py-4 font-bold text-right">盈亏</th>
              <th className="px-6 py-4 font-bold text-right">当前总市值</th>
              <th className="px-6 py-4 font-bold text-right">操作</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[#F8F9FA] bg-white text-[#1A1A1A]">
            {holdings.length === 0 ? (
              <tr>
                <td colSpan={7} className="px-6 py-12 text-center text-sm text-[#ADB5BD]">
                  暂无资产明细，请在上方点击"录入资产"开始构建组合。
                </td>
              </tr>
            ) : (
              holdings.map((h) => {
                const def = ASSET_DEFINITIONS[h.assetId]
                const isExpanded = expandedId === h.id

                return (
                  <React.Fragment key={h.id}>
                    <tr
                      className="hover:bg-[#F8F9FA] transition-colors group cursor-pointer"
                      onClick={() => setExpandedId(isExpanded ? null : h.id)}
                    >
                      <td className="px-6 py-5 flex items-center gap-3">
                        <AssetIcon assetId={h.assetId} />
                        <div>
                          <p className="text-sm font-medium">{def.name}</p>
                        </div>
                      </td>
                      <td className="px-6 py-5">
                        {h.symbol ? (
                          <div>
                            <p className="text-sm font-mono flex items-center gap-2">
                              {h.symbol}
                              {h.lots && h.lots.length > 0 && (
                                <span className="text-[10px] bg-gray-100 text-gray-500 px-1.5 py-0.5 rounded">
                                  {h.lots.length} 笔
                                </span>
                              )}
                            </p>
                            <div className="flex items-center gap-2 mt-0.5">
                              <p
                                className="text-[10px] text-[#ADB5BD] truncate max-w-37.5"
                                title={h.name}
                              >
                                {h.name}
                              </p>
                              <span className="text-[10px] bg-blue-50 text-blue-600 px-1.5 py-0.5 rounded">
                                {h.currency || "CNY"}
                              </span>
                            </div>
                          </div>
                        ) : (
                          <div className="flex items-center gap-2">
                            <p className="text-sm font-mono">{h.name || "手工资产"}</p>
                            {h.lots && h.lots.length > 0 && (
                              <span className="text-[10px] bg-gray-100 text-gray-500 px-1.5 py-0.5 rounded">
                                {h.lots.length} 笔
                              </span>
                            )}
                            <span className="text-[10px] bg-blue-50 text-blue-600 px-1.5 py-0.5 rounded">
                              {h.currency || "CNY"}
                            </span>
                          </div>
                        )}
                      </td>
                      <td className="px-6 py-5 text-right font-mono text-sm text-[#495057]">
                        {h.symbol ? (
                          <div>
                            <p>{formatPrice(h.price, h.currency || "CNY")}</p>
                            <p className="text-[10px] text-[#ADB5BD]">× {formatShares(h.shares)}</p>
                          </div>
                        ) : toDecimal(h.shares).isPositive() ? (
                          <div>
                            <p>
                              {formatPrice(
                                toDecimal(h.value).div(h.shares).toString(),
                                h.currency || "CNY"
                              )}
                            </p>
                            <p className="text-[10px] text-[#ADB5BD]">× {formatShares(h.shares)}</p>
                          </div>
                        ) : (
                          <span className="text-[#ADB5BD] text-xs">-</span>
                        )}
                      </td>
                      <td className="px-6 py-5 text-right font-mono text-sm text-[#495057]">
                        {(() => {
                          const hasCost = Boolean(h.cost && !toDecimal(h.cost).isZero())
                          const hasDividends = toDecimal(h.totalDividends || "0").isPositive()
                          if (!hasCost && !hasDividends) {
                            return <span className="text-[#ADB5BD] text-xs">-</span>
                          }
                          return (
                            <div>
                              <p>
                                {hasCost ? formatCurrencyByCode(h.cost, h.currency || "CNY") : "-"}
                              </p>
                              {hasDividends && (
                                <p className="text-[10px] text-yellow-600">
                                  累计分红{" "}
                                  {formatCurrencyByCode(
                                    h.totalDividends || "0",
                                    h.currency || "CNY"
                                  )}
                                </p>
                              )}
                            </div>
                          )
                        })()}
                      </td>
                      <td className="px-6 py-5 text-right font-mono text-sm text-[#495057]">
                        {(() => {
                          const value = toDecimal(h.value)
                          const cost = toDecimal(h.cost)
                          if (
                            !Number.isFinite(value.toNumber()) ||
                            !Number.isFinite(cost.toNumber())
                          ) {
                            return <span className="text-[#ADB5BD] text-xs">-</span>
                          }
                          const profit = value.minus(cost)
                          const isPositive = profit.isPositive()
                          const profitColor = profit.isZero()
                            ? "text-[#6C757D]"
                            : getProfitColor(isPositive, colorScheme)
                          const hasActivity =
                            (h.lots && h.lots.length > 0) ||
                            !value.isZero() ||
                            !cost.isZero() ||
                            toDecimal(h.totalDividends || "0").isPositive()
                          return (
                            <div>
                              <p className={profitColor}>
                                {isPositive ? "+" : ""}
                                {formatCurrencyByCode(profit.toString(), h.currency || "CNY")}
                              </p>
                              {cost.isPositive() ? (
                                <p className={`text-[10px] ${profitColor}`}>
                                  {isPositive ? "+" : ""}
                                  {formatPercent(profit.div(cost).toNumber())}
                                </p>
                              ) : hasActivity ? (
                                <p className="text-[10px] text-emerald-600">
                                  已回本
                                  {cost.isNegative()
                                    ? ` · 净回收 ${formatCurrencyByCode(cost.abs().toString(), h.currency || "CNY")}`
                                    : ""}
                                </p>
                              ) : (
                                <p className="text-[10px] text-[#ADB5BD]">-</p>
                              )}
                            </div>
                          )
                        })()}
                      </td>
                      <td
                        className="px-6 py-5 text-right font-medium text-sm font-mono"
                        onClick={(e) => e.stopPropagation()}
                      >
                        {editingValueId === h.id ? (
                          <div className="flex items-center justify-end gap-2">
                            {h.accounts && h.accounts.length > 1 && (
                              <select
                                value={editingValueHoldingId || h.accounts[0].holdingId}
                                onChange={(e) => {
                                  const nextHid = e.target.value
                                  setEditingValueHoldingId(nextHid)
                                  const acc = h.accounts.find((a) => a.holdingId === nextHid)
                                  if (acc) setTempEditValue(acc.value.toString())
                                }}
                                className="px-2 py-1 border border-[#E9ECEF] rounded text-xs bg-white focus:outline-none focus:border-[#1A1A1A]"
                              >
                                {h.accounts.map((acc) => (
                                  <option key={acc.holdingId} value={acc.holdingId}>
                                    {acc.accountName || "未分配"}
                                  </option>
                                ))}
                              </select>
                            )}
                            <input
                              type="number"
                              value={tempEditValue}
                              onChange={(e) => setTempEditValue(e.target.value)}
                              className="w-24 px-2 py-1 border border-[#E9ECEF] rounded text-xs focus:outline-none focus:border-[#1A1A1A] font-mono text-right"
                              autoFocus
                            />
                            <button
                              onClick={async () => {
                                const val = parseNonNegativeDecimal(tempEditValue)
                                if (!val) {
                                  showToast("请输入有效的非负估值", "error")
                                  return
                                }
                                try {
                                  await onUpdateHolding(editingValueHoldingId || h.id, {
                                    value: val.toString(),
                                  })
                                  setEditingValueId(null)
                                  setEditingValueHoldingId(null)
                                } catch (e) {
                                  showToast(
                                    e instanceof Error ? e.message : "更新估值失败",
                                    "error"
                                  )
                                }
                              }}
                              className="text-[10px] text-white bg-[#1A1A1A] px-2 py-1 rounded hover:opacity-90"
                            >
                              保存
                            </button>
                            <button
                              onClick={() => {
                                setEditingValueId(null)
                                setEditingValueHoldingId(null)
                              }}
                              className="text-[10px] text-[#ADB5BD] hover:text-[#1A1A1A]"
                            >
                              取消
                            </button>
                          </div>
                        ) : (
                          formatCurrencyByCode(h.value, h.currency || "CNY")
                        )}
                      </td>
                      <td
                        className="px-6 py-5 text-right space-x-2"
                        onClick={(e) => e.stopPropagation()}
                      >
                        <button
                          onClick={() => setBuyingHolding(h)}
                          className="text-[10px] uppercase tracking-wider text-[#1A1A1A] hover:text-green-600 font-bold transition-colors"
                          title="买入"
                        >
                          Buy
                        </button>
                        {!h.symbol && (
                          <button
                            onClick={() => {
                              setEditingValueId(h.id)
                              if (h.accounts && h.accounts.length > 1) {
                                setEditingValueHoldingId(h.accounts[0].holdingId)
                                setTempEditValue(h.accounts[0].value.toString())
                              } else {
                                setEditingValueHoldingId(h.accounts?.[0]?.holdingId || h.id)
                                setTempEditValue(h.value.toString())
                              }
                            }}
                            className="text-[10px] uppercase tracking-wider text-[#1A1A1A] hover:text-blue-600 font-bold transition-colors"
                            title="更新估值"
                          >
                            Update
                          </button>
                        )}
                        <button
                          onClick={() => setSellingHolding(h)}
                          className="text-[10px] uppercase tracking-wider text-[#1A1A1A] hover:text-orange-500 font-bold transition-colors"
                          title="卖出"
                        >
                          Sell
                        </button>
                        <button
                          onClick={() => setDividendHolding(h)}
                          className="text-[10px] uppercase tracking-wider text-[#1A1A1A] hover:text-yellow-600 font-bold transition-colors"
                          title="分红"
                        >
                          Div
                        </button>
                        <button
                          onClick={() => setDeletingHolding(h)}
                          className="text-[10px] uppercase tracking-wider text-[#ADB5BD] hover:text-orange-500 font-bold transition-colors"
                        >
                          Del
                        </button>
                      </td>
                    </tr>

                    {isExpanded &&
                      (() => {
                        const groups = lotGroupsByHolding.get(h.id) || []
                        return (
                          <tr className="bg-[#F8F9FA]">
                            <td colSpan={7} className="px-6 pb-4">
                              <div className="space-y-3">
                                {groups.map((group, gi) => {
                                  const groupKey = `${h.id}-${group.holdingId}`
                                  const isCollapsed = collapsedAccounts.has(groupKey)
                                  return (
                                    <div key={gi} className={`${gi > 0 ? "mt-4" : ""}`}>
                                      {group.name && group.lots.length > 0 && (
                                        <div
                                          className="flex items-center justify-between px-3 py-2 rounded cursor-pointer select-none hover:bg-[#E9ECEF] transition-colors mb-2"
                                          onClick={() =>
                                            setCollapsedAccounts((prev) => {
                                              const next = new Set(prev)
                                              if (next.has(groupKey)) next.delete(groupKey)
                                              else next.add(groupKey)
                                              return next
                                            })
                                          }
                                        >
                                          <div className="flex items-center gap-2">
                                            <span
                                              className="text-[10px] text-[#ADB5BD] transition-transform"
                                              style={{
                                                transform: isCollapsed
                                                  ? "rotate(-90deg)"
                                                  : "rotate(0)",
                                              }}
                                            >
                                              ▼
                                            </span>
                                            <span className="text-xs font-semibold text-[#1A1A1A]">
                                              {group.name}
                                            </span>
                                          </div>
                                          <span className="text-[10px] text-[#6C757D]">
                                            {group.lots.length} 个记录
                                          </span>
                                        </div>
                                      )}
                                      {!isCollapsed && (
                                        <div className="space-y-1">
                                          {group.lots.map((lot) =>
                                            renderLot(h, lot, group.holdingId)
                                          )}
                                        </div>
                                      )}
                                    </div>
                                  )
                                })}
                                {expandedDividends.length > 0 && (
                                  <div className="mt-3 pt-3 border-t border-[#DEE2E6]">
                                    <div className="text-xs font-medium text-[#6C757D] mb-2">
                                      分红记录
                                    </div>
                                    {expandedDividends.map((div) => {
                                      const divAccountName =
                                        h.accounts && h.accounts.length > 1
                                          ? h.accounts.find((a) => a.holdingId === div.holdingId)
                                              ?.accountName
                                          : undefined
                                      return (
                                        <div
                                          key={div.id}
                                          className="flex justify-between items-center text-xs font-mono pb-2"
                                        >
                                          <span className="flex items-center gap-2">
                                            <span className="text-[9px] bg-yellow-100 text-yellow-600 px-1.5 py-0.5 rounded font-bold">
                                              {div.type === "reinvest" ? "再投资" : "现金"}
                                            </span>
                                            {divAccountName && (
                                              <span className="text-[10px] bg-gray-100 text-[#6C757D] px-1.5 py-0.5 rounded">
                                                {divAccountName}
                                              </span>
                                            )}
                                            {new Date(div.paymentDate).toLocaleDateString()}
                                          </span>
                                          <div className="flex items-center gap-2 text-right">
                                            <span className="w-24 text-right text-yellow-600">
                                              +
                                              {formatCurrencyByCode(
                                                div.netAmount,
                                                div.currency || "CNY"
                                              )}
                                            </span>
                                            {div.type === "reinvest" &&
                                              toDecimal(div.reinvestedShares).isPositive() && (
                                                <span className="w-20 text-right text-[#6C757D]">
                                                  ×{formatShares(div.reinvestedShares)}
                                                </span>
                                              )}
                                            <button
                                              onClick={() => setEditingDividend(div)}
                                              className="text-[10px] text-[#ADB5BD] hover:text-[#495057] transition-colors"
                                            >
                                              编辑
                                            </button>
                                            <button
                                              onClick={() => setDeletingDividend(div)}
                                              className="text-[10px] text-[#ADB5BD] hover:text-red-500 transition-colors"
                                            >
                                              删除
                                            </button>
                                          </div>
                                        </div>
                                      )
                                    })}
                                  </div>
                                )}
                              </div>
                            </td>
                          </tr>
                        )
                      })()}
                  </React.Fragment>
                )
              })
            )}
          </tbody>
        </table>
      </div>

      {sellingHolding && (
        <SellModal
          portfolioId={portfolioId}
          holding={sellingHolding}
          displayCurrency={displayCurrency}
          onConfirm={handleSellConfirm}
          onClose={() => setSellingHolding(null)}
          accounts={accounts}
        />
      )}

      {buyingHolding && (
        <BuyModal
          portfolioId={portfolioId}
          holding={buyingHolding}
          onConfirm={handleBuyConfirm}
          onClose={() => setBuyingHolding(null)}
          accounts={accounts}
        />
      )}

      {dividendHolding && (
        <DividendModal
          portfolioId={portfolioId}
          holding={dividendHolding}
          onConfirm={handleDividendConfirm}
          onClose={() => setDividendHolding(null)}
        />
      )}

      {deletingHolding && (
        <ConfirmDialog
          title="删除资产"
          message={
            deletingHolding.accounts && deletingHolding.accounts.length > 1
              ? `确定删除 ${deletingHolding.name || deletingHolding.symbol || "此资产"}（包含全部 ${deletingHolding.accounts.length} 个账户的持仓）？此操作不可撤销。`
              : `确定删除 ${deletingHolding.name || deletingHolding.symbol || "此资产"}？此操作不可撤销。`
          }
          onConfirm={async () => {
            const ids = getHoldingIds(deletingHolding)
            setDeletingHolding(null)
            try {
              for (const hid of ids) {
                await onRemoveHolding(hid)
              }
            } catch (e) {
              showToast(e instanceof Error ? e.message : "删除资产失败", "error")
            }
          }}
          onCancel={() => setDeletingHolding(null)}
        />
      )}

      {deletingDividend && (
        <ConfirmDialog
          title="删除分红记录"
          message={`确定删除此分红记录？${deletingDividend.type === "reinvest" ? "再投资份额将被撤销。" : "可用资金将被扣除。"}此操作不可撤销。`}
          onConfirm={async () => {
            try {
              await api.deleteDividend(portfolioId, deletingDividend.id)
              setExpandedDividends((prev) => prev.filter((d) => d.id !== deletingDividend.id))
              const freshHoldings = await api.fetchHoldings(portfolioId)
              setHoldings(freshHoldings)
              await onRefreshAvailableFunds()
            } catch (e) {
              showToast(e instanceof Error ? e.message : "删除分红失败", "error")
            }
            setDeletingDividend(null)
          }}
          onCancel={() => setDeletingDividend(null)}
        />
      )}

      {deletingLot && (
        <ConfirmDialog
          title="删除交易记录"
          message="确定删除此交易记录？此操作不可撤销。"
          onConfirm={async () => {
            await deleteEditLot(deletingLot.holdingId, deletingLot.holding, deletingLot.lotId)
            setDeletingLot(null)
          }}
          onCancel={() => setDeletingLot(null)}
        />
      )}

      {editingDividend &&
        (() => {
          const h = holdings.find((item) => getHoldingIds(item).includes(editingDividend.holdingId))
          if (!h) return null
          return (
            <DividendModal
              portfolioId={portfolioId}
              holding={h}
              dividend={editingDividend}
              onConfirm={async () => {
                setEditingDividend(null)
                try {
                  const freshDividends = await fetchMergedDividends(portfolioId, getHoldingIds(h))
                  setExpandedDividends(freshDividends)
                  const freshHoldings = await api.fetchHoldings(portfolioId)
                  setHoldings(freshHoldings)
                  await onRefreshAvailableFunds()
                } catch (e) {
                  showToast(e instanceof Error ? e.message : "刷新分红记录失败", "error")
                }
              }}
              onClose={() => setEditingDividend(null)}
            />
          )
        })()}
    </div>
  )
}
