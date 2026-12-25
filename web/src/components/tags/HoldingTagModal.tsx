import { useId, useMemo, useState } from "react"
import { Plus, Tag as TagIcon } from "lucide-react"
import { TAG_COLOR_PRESETS, type Holding, type Tag } from "../../types"
import { groupLabel, sortTags } from "../../lib/tagAnalytics"
import { cn } from "../../utils"
import { Modal, ModalFooter, ModalHeader } from "../ui/Modal"
import { BTN_GHOST, BTN_PRIMARY, INPUT_COMPACT_CLASS } from "../ui/styles"
import TagBadge from "./TagBadge"

interface HoldingTagModalProps {
  holding: Pick<Holding, "id" | "symbol" | "name" | "tags">
  allTags: Tag[]
  onSave: (tagIds: string[]) => Promise<void>
  onQuickCreateTag?: (payload: { name: string; groupName?: string; color?: string }) => Promise<Tag>
  onClose: () => void
}

export default function HoldingTagModal({
  holding,
  allTags,
  onSave,
  onQuickCreateTag,
  onClose,
}: HoldingTagModalProps) {
  const titleId = useId()
  const [selectedIds, setSelectedIds] = useState<string[]>(() =>
    (holding.tags ?? []).map((t) => t.id)
  )
  const [saving, setSaving] = useState(false)
  const [quickName, setQuickName] = useState("")
  const [quickGroup, setQuickGroup] = useState("")
  const [quickColor, setQuickColor] = useState<string>(TAG_COLOR_PRESETS[0])
  const [creating, setCreating] = useState(false)
  const [errorMsg, setErrorMsg] = useState("")

  const grouped = useMemo(() => {
    const sorted = sortTags(allTags)
    const map = new Map<string, Tag[]>()
    for (const tg of sorted) {
      const grp = tg.groupName || ""
      const list = map.get(grp) ?? []
      list.push(tg)
      map.set(grp, list)
    }
    return Array.from(map.entries())
  }, [allTags])

  const selectedSet = useMemo(() => new Set(selectedIds), [selectedIds])

  const toggleTag = (id: string) => {
    setSelectedIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]))
  }

  const handleQuickCreate = async () => {
    if (!onQuickCreateTag) return
    const trimmed = quickName.trim()
    if (!trimmed) {
      setErrorMsg("请输入新标签名称")
      return
    }
    setCreating(true)
    setErrorMsg("")
    try {
      const created = await onQuickCreateTag({
        name: trimmed,
        groupName: quickGroup.trim(),
        color: quickColor,
      })
      setSelectedIds((prev) => (prev.includes(created.id) ? prev : [...prev, created.id]))
      setQuickName("")
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : "快速创建标签失败")
    } finally {
      setCreating(false)
    }
  }

  const handleSave = async () => {
    setSaving(true)
    setErrorMsg("")
    try {
      await onSave(selectedIds)
      onClose()
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : "保存持仓标签失败")
    } finally {
      setSaving(false)
    }
  }

  const holdingLabel = holding.symbol
    ? `${holding.symbol}${holding.name ? ` · ${holding.name}` : ""}`
    : holding.name || "手工资产"

  return (
    <Modal onClose={onClose} titleId={titleId} maxWidthClass="max-w-lg" backdropAlign="responsive">
      <ModalHeader
        title="编辑持仓标签"
        subtitle={holdingLabel}
        titleId={titleId}
        icon={<TagIcon className="h-5 w-5" />}
        onClose={onClose}
      />

      <div className="scrollbar-thin max-h-[60vh] space-y-4 overflow-y-auto px-4 py-4 sm:px-6">
        {errorMsg && (
          <div
            role="alert"
            className="rounded-xl border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-700"
          >
            {errorMsg}
          </div>
        )}

        {grouped.length === 0 ? (
          <p className="rounded-xl border border-dashed border-[#DCE0E8] px-4 py-6 text-center text-xs text-[#9AA2B1]">
            还没有标签，可在下方快速新建并绑定到该持仓。
          </p>
        ) : (
          <div className="space-y-3">
            {grouped.map(([grp, list]) => (
              <div key={grp || "__ungrouped__"} className="space-y-1.5">
                <p className="text-xs font-semibold text-[#5A6272]">{groupLabel(grp)}</p>
                <div className="flex flex-wrap gap-1.5">
                  {list.map((tg) => (
                    <TagBadge
                      key={tg.id}
                      tag={tg}
                      size="sm"
                      active={selectedSet.has(tg.id)}
                      onClick={() => toggleTag(tg.id)}
                    />
                  ))}
                </div>
              </div>
            ))}
          </div>
        )}

        {onQuickCreateTag && (
          <div className="space-y-2 rounded-xl border border-[#EEF0F4] bg-[#FAFBFD] p-3">
            <p className="text-[11px] font-semibold text-[#4B5262]">快速新建标签</p>
            <div className="flex flex-wrap items-center gap-2">
              <input
                type="text"
                aria-label="新标签名称"
                placeholder="标签名称"
                value={quickName}
                onChange={(e) => setQuickName(e.target.value)}
                maxLength={50}
                className={cn(INPUT_COMPACT_CLASS, "h-8 min-w-28 flex-1 text-xs")}
              />
              <input
                type="text"
                aria-label="新标签分组"
                placeholder="分组（可选）"
                value={quickGroup}
                onChange={(e) => setQuickGroup(e.target.value)}
                maxLength={50}
                className={cn(INPUT_COMPACT_CLASS, "h-8 w-24 text-xs")}
              />
              <button
                type="button"
                disabled={creating}
                onClick={() => void handleQuickCreate()}
                className={cn(BTN_PRIMARY, "h-8 px-2.5 text-xs")}
              >
                <Plus className="h-3.5 w-3.5" />
                添加
              </button>
            </div>
            <div className="flex flex-wrap items-center gap-1.5">
              {TAG_COLOR_PRESETS.slice(0, 8).map((hex) => (
                <button
                  key={hex}
                  type="button"
                  onClick={() => setQuickColor(hex)}
                  aria-label={`选择颜色 ${hex}`}
                  className={cn(
                    "h-4 w-4 rounded-full ring-1 ring-black/10",
                    quickColor === hex && "ring-2 ring-[#14161A] ring-offset-1"
                  )}
                  style={{ backgroundColor: hex }}
                />
              ))}
            </div>
          </div>
        )}
      </div>

      <ModalFooter>
        <span className="mr-auto text-xs text-[#767E8F]">已选 {selectedIds.length} 个标签</span>
        <button type="button" onClick={onClose} className={BTN_GHOST}>
          取消
        </button>
        <button
          type="button"
          disabled={saving}
          onClick={() => void handleSave()}
          className={BTN_PRIMARY}
        >
          {saving ? "保存中..." : "保存标签"}
        </button>
      </ModalFooter>
    </Modal>
  )
}
