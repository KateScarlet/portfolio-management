import { useState } from "react"
import { X } from "lucide-react"
import type { Account, Holding, MergedHolding, Portfolio } from "../../types"
import { formatShares } from "../../utils"

interface MoveHoldingModalProps {
  holding: MergedHolding
  portfolioId: string
  manualAccounts: Account[]
  portfolios: Portfolio[]
  apiAccountIds: Set<string>
  onSave: (targetHoldingId: string, updates: Partial<Holding>) => Promise<void>
  onClose: () => void
}

export default function MoveHoldingModal({
  holding,
  portfolioId,
  manualAccounts,
  portfolios,
  apiAccountIds,
  onSave,
  onClose,
}: MoveHoldingModalProps) {
  const subs = holding.accounts || []
  const [targetHoldingId, setTargetHoldingId] = useState(() => subs[0]?.holdingId || holding.id)
  const [accountId, setAccountId] = useState(() => subs[0]?.accountId || holding.accountId)
  const [targetPortfolioId, setTargetPortfolioId] = useState(portfolioId)
  const [saving, setSaving] = useState(false)

  const currentSub = subs.find((a) => a.holdingId === targetHoldingId)
  const currentAccountId = currentSub?.accountId || holding.accountId
  const isSelectedAPI = apiAccountIds.has(currentAccountId)

  const handleConfirm = async () => {
    const updates: Partial<Holding> = {}
    if (!isSelectedAPI && accountId && accountId !== currentAccountId) {
      updates.accountId = accountId
    }
    if (targetPortfolioId && targetPortfolioId !== portfolioId) {
      updates.portfolioId = targetPortfolioId
    }
    if (!updates.accountId && !updates.portfolioId) {
      onClose()
      return
    }

    setSaving(true)
    try {
      await onSave(targetHoldingId, updates)
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
      <div className="w-full max-w-sm rounded-2xl border border-[#E6E9EF] bg-white p-5 shadow-xl">
        <div className="flex items-center justify-between">
          <h3 className="text-base font-semibold text-[#14161A]">调整持仓组合 / 账户</h3>
          <button
            type="button"
            onClick={onClose}
            className="rounded-lg p-1 text-[#9AA2B1] hover:bg-[#F4F5F7] hover:text-[#14161A]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
        <p className="mt-1 text-xs text-[#5A6272]">
          {holding.name || holding.symbol}
          {holding.symbol ? `（${holding.symbol}）` : ""}
        </p>

        {subs.length > 1 && (
          <div className="mt-3">
            <label className="mb-1 block text-xs font-medium text-[#5A6272]">
              选择要调整的子持仓
            </label>
            <select
              value={targetHoldingId}
              onChange={(e) => {
                const nextId = e.target.value
                setTargetHoldingId(nextId)
                const sub = subs.find((a) => a.holdingId === nextId)
                if (sub) setAccountId(sub.accountId)
              }}
              className="w-full rounded-xl border border-[#DCE0E8] bg-white px-3 py-2 text-sm text-[#14161A] focus:border-indigo-500 focus:outline-none"
            >
              {subs.map((a) => (
                <option key={a.holdingId} value={a.holdingId}>
                  {a.accountName}
                  {apiAccountIds.has(a.accountId) ? " [API]" : ""}（{formatShares(a.shares)}）
                </option>
              ))}
            </select>
          </div>
        )}

        {isSelectedAPI ? (
          <p className="mt-3 rounded-lg bg-indigo-50 px-2.5 py-2 text-[11px] text-indigo-800">
            API 托管持仓不可更换账户，仅支持调整所属投资组合（后续同步将保留新的组合归属）。
          </p>
        ) : (
          manualAccounts.length > 0 && (
            <div className="mt-3">
              <label className="mb-1 block text-xs font-medium text-[#5A6272]">所属账户</label>
              <select
                value={accountId}
                onChange={(e) => setAccountId(e.target.value)}
                className="w-full rounded-xl border border-[#DCE0E8] bg-white px-3 py-2 text-sm text-[#14161A] focus:border-indigo-500 focus:outline-none"
              >
                {manualAccounts.map((acc) => (
                  <option key={acc.id} value={acc.id}>
                    {acc.name}
                  </option>
                ))}
              </select>
            </div>
          )
        )}

        {portfolios.length > 0 && (
          <div className="mt-3">
            <label className="mb-1 block text-xs font-medium text-[#5A6272]">所属组合</label>
            <select
              value={targetPortfolioId}
              onChange={(e) => setTargetPortfolioId(e.target.value)}
              className="w-full rounded-xl border border-[#DCE0E8] bg-white px-3 py-2 text-sm text-[#14161A] focus:border-indigo-500 focus:outline-none"
            >
              {portfolios.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                  {p.id === portfolioId ? "（当前）" : ""}
                </option>
              ))}
            </select>
          </div>
        )}

        {targetPortfolioId && targetPortfolioId !== portfolioId && (
          <p className="mt-2.5 rounded-lg bg-amber-50 px-2.5 py-2 text-[11px] text-amber-800">
            跨组合迁移会一并迁移该持仓关联的分红记录，不会变动原组合的可用资金余额。
          </p>
        )}

        <div className="mt-4 flex justify-end gap-2">
          <button
            type="button"
            onClick={onClose}
            disabled={saving}
            className="rounded-xl border border-[#DCE0E8] bg-white px-4 py-2 text-xs font-medium text-[#4B5262] hover:bg-[#F4F5F7] disabled:opacity-50"
          >
            取消
          </button>
          <button
            type="button"
            onClick={() => void handleConfirm()}
            disabled={saving}
            className="rounded-xl bg-[#14161A] px-4 py-2 text-xs font-medium text-white hover:bg-[#2B303B] disabled:opacity-50"
          >
            {saving ? "保存中..." : "确认调整"}
          </button>
        </div>
      </div>
    </div>
  )
}
