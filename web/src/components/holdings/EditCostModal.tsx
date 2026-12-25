import { useState } from "react"
import { X } from "lucide-react"
import type { MergedHolding } from "../../types"

interface EditCostModalProps {
  holding: MergedHolding
  apiAccountIds: Set<string>
  onSave: (targetHoldingId: string, costPrice: string) => Promise<void>
  onClose: () => void
  onInvalidInput: (msg: string) => void
}

export default function EditCostModal({
  holding,
  apiAccountIds,
  onSave,
  onClose,
  onInvalidInput,
}: EditCostModalProps) {
  const apiSubs = (holding.accounts || []).filter((a) => apiAccountIds.has(a.accountId))
  const [targetId, setTargetId] = useState(
    () => apiSubs[0]?.holdingId || holding.accounts?.[0]?.holdingId || holding.id
  )
  const [costPrice, setCostPrice] = useState(() => String(holding.costPrice || ""))
  const [saving, setSaving] = useState(false)

  const handleSubmit = async () => {
    const trimmed = costPrice.trim()
    const parsed = Number(trimmed)
    if (trimmed === "" || Number.isNaN(parsed) || parsed < 0) {
      onInvalidInput("请输入有效的非负成本价")
      return
    }
    setSaving(true)
    try {
      await onSave(targetId, trimmed)
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
      <div className="w-full max-w-sm rounded-2xl border border-[#E6E9EF] bg-white p-5 shadow-xl">
        <div className="flex items-center justify-between">
          <h3 className="text-base font-semibold text-[#14161A]">覆盖 API 持仓成本价</h3>
          <button
            type="button"
            onClick={onClose}
            className="rounded-lg p-1 text-[#9AA2B1] hover:bg-[#F4F5F7] hover:text-[#14161A]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
        <p className="mt-1 text-xs text-[#5A6272]">
          {holding.name || holding.symbol}（{holding.currency || "USD"}
          ）。修改后将标记为手工成本覆盖，后续 API 同步仅更新数量与行情，不再覆盖此成本价。
        </p>
        {apiSubs.length > 1 && (
          <div className="mt-3">
            <label className="mb-1 block text-xs font-medium text-[#5A6272]">目标账户</label>
            <select
              value={targetId}
              onChange={(e) => setTargetId(e.target.value)}
              className="w-full rounded-xl border border-[#DCE0E8] bg-white px-3 py-2 text-sm text-[#14161A] focus:border-indigo-500 focus:outline-none"
            >
              {apiSubs.map((a) => (
                <option key={a.holdingId} value={a.holdingId}>
                  {a.accountName}
                </option>
              ))}
            </select>
          </div>
        )}
        <div className="mt-3">
          <label className="mb-1 block text-xs font-medium text-[#5A6272]">期初/持仓成本单价</label>
          <input
            type="number"
            inputMode="decimal"
            step="any"
            min="0"
            value={costPrice}
            onChange={(e) => setCostPrice(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") void handleSubmit()
            }}
            placeholder="请输入真实买入均价"
            className="w-full rounded-xl border border-[#DCE0E8] bg-white px-3 py-2 font-mono text-sm text-[#14161A] focus:border-indigo-500 focus:outline-none"
            autoFocus
          />
        </div>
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
            onClick={() => void handleSubmit()}
            disabled={saving}
            className="rounded-xl bg-[#14161A] px-4 py-2 text-xs font-medium text-white hover:bg-[#2B303B] disabled:opacity-50"
          >
            {saving ? "保存中..." : "保存成本价"}
          </button>
        </div>
      </div>
    </div>
  )
}
