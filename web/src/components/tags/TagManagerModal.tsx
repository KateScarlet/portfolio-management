import { useId, useMemo, useState } from "react"
import { AlertTriangle, Check, Pencil, Plus, Tag as TagIcon, Target, Trash2, X } from "lucide-react"
import {
  TAG_COLOR_PRESETS,
  TAG_GROUP_PRESETS,
  type PortfolioTagTarget,
  type Tag,
} from "../../types"
import type { PortfolioTagBreakdown } from "../../lib/tagAnalytics"
import { groupLabel, sortTags } from "../../lib/tagAnalytics"
import { cn, formatPercent } from "../../utils"
import ConfirmDialog from "../ConfirmDialog"
import { Modal, ModalFooter, ModalHeader } from "../ui/Modal"
import {
  BADGE_NEUTRAL,
  BTN_GHOST,
  BTN_PRIMARY,
  BTN_SECONDARY,
  INPUT_COMPACT_CLASS,
  LABEL_CLASS,
} from "../ui/styles"

interface TagManagerModalProps {
  tags: Tag[]
  initialTab?: "tags" | "targets"
  portfolioId?: string
  portfolioName?: string
  tagTargets?: PortfolioTagTarget[]
  breakdown?: PortfolioTagBreakdown
  onCreateTag: (payload: {
    name: string
    groupName?: string
    color?: string
    sortOrder?: number
  }) => Promise<Tag>
  onUpdateTag: (
    id: string,
    updates: { name?: string; groupName?: string; color?: string; sortOrder?: number }
  ) => Promise<Tag>
  onDeleteTag: (id: string) => Promise<void>
  onSaveTargets?: (targets: { tagId: string; targetPct: string }[]) => Promise<void>
  onClose: () => void
}

function groupTagsMap(tags: Tag[]): [string, Tag[]][] {
  const sorted = sortTags(tags)
  const map = new Map<string, Tag[]>()
  for (const tg of sorted) {
    const g = tg.groupName || ""
    const list = map.get(g) ?? []
    list.push(tg)
    map.set(g, list)
  }
  return Array.from(map.entries())
}

export default function TagManagerModal({
  tags,
  initialTab = "tags",
  portfolioId,
  portfolioName,
  tagTargets = [],
  breakdown,
  onCreateTag,
  onUpdateTag,
  onDeleteTag,
  onSaveTargets,
  onClose,
}: TagManagerModalProps) {
  const titleId = useId()
  const hasTargetsTab = Boolean(portfolioId && onSaveTargets)
  const [tab, setTab] = useState<"tags" | "targets">(
    hasTargetsTab && initialTab === "targets" ? "targets" : "tags"
  )

  // Create form state
  const [newName, setNewName] = useState("")
  const [newGroup, setNewGroup] = useState("")
  const [newColor, setNewColor] = useState<string>(TAG_COLOR_PRESETS[0])
  const [creating, setCreating] = useState(false)
  const [errorMsg, setErrorMsg] = useState("")

  // Inline edit state
  const [editingId, setEditingId] = useState<string | null>(null)
  const [editName, setEditName] = useState("")
  const [editGroup, setEditGroup] = useState("")
  const [editColor, setEditColor] = useState<string>(TAG_COLOR_PRESETS[0])
  const [savingEdit, setSavingEdit] = useState(false)

  // Delete confirm
  const [deletingTag, setDeletingTag] = useState<Tag | null>(null)

  // Targets state
  const [targetDraft, setTargetDraft] = useState<Record<string, string>>(() => {
    const init: Record<string, string> = {}
    for (const t of tagTargets) {
      init[t.tagId] = t.targetPct
    }
    return init
  })
  const [savingTargets, setSavingTargets] = useState(false)

  const groupedTags = useMemo(() => groupTagsMap(tags), [tags])

  const existingGroups = useMemo(() => {
    const set = new Set<string>(TAG_GROUP_PRESETS)
    for (const tg of tags) {
      if (tg.groupName) set.add(tg.groupName)
    }
    return Array.from(set)
  }, [tags])

  const weightByTagId = useMemo(() => {
    const map = new Map<string, number>()
    for (const item of breakdown?.items ?? []) {
      map.set(item.tag.id, item.weight)
    }
    return map
  }, [breakdown])

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault()
    const trimmed = newName.trim()
    if (!trimmed) {
      setErrorMsg("请输入标签名称")
      return
    }
    setCreating(true)
    setErrorMsg("")
    try {
      await onCreateTag({
        name: trimmed,
        groupName: newGroup.trim(),
        color: newColor.trim() || TAG_COLOR_PRESETS[0],
      })
      setNewName("")
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : "创建标签失败")
    } finally {
      setCreating(false)
    }
  }

  const startEdit = (tg: Tag) => {
    setEditingId(tg.id)
    setEditName(tg.name)
    setEditGroup(tg.groupName || "")
    setEditColor(tg.color || TAG_COLOR_PRESETS[0])
    setErrorMsg("")
  }

  const handleSaveEdit = async (id: string) => {
    if (!editName.trim()) {
      setErrorMsg("标签名称不能为空")
      return
    }
    setSavingEdit(true)
    setErrorMsg("")
    try {
      await onUpdateTag(id, {
        name: editName.trim(),
        groupName: editGroup.trim(),
        color: editColor.trim() || TAG_COLOR_PRESETS[0],
      })
      setEditingId(null)
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : "更新标签失败")
    } finally {
      setSavingEdit(false)
    }
  }

  const handleConfirmDelete = async () => {
    if (!deletingTag) return
    const target = deletingTag
    setDeletingTag(null)
    setErrorMsg("")
    try {
      await onDeleteTag(target.id)
      setTargetDraft((prev) => {
        const next = { ...prev }
        delete next[target.id]
        return next
      })
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : "删除标签失败")
    }
  }

  const handleSaveTargets = async () => {
    if (!onSaveTargets) return
    const payload: { tagId: string; targetPct: string }[] = []
    for (const tg of tags) {
      const raw = (targetDraft[tg.id] ?? "").trim()
      if (!raw) continue
      const num = Number(raw)
      if (!Number.isFinite(num) || num < 0 || num > 100) {
        setErrorMsg(`「${tg.name}」的目标占比须在 0 到 100 之间`)
        return
      }
      if (num > 0) {
        payload.push({ tagId: tg.id, targetPct: raw })
      }
    }
    setSavingTargets(true)
    setErrorMsg("")
    try {
      await onSaveTargets(payload)
      onClose()
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : "保存目标占比失败")
    } finally {
      setSavingTargets(false)
    }
  }

  return (
    <>
      <Modal
        onClose={onClose}
        titleId={titleId}
        maxWidthClass="max-w-2xl"
        backdropAlign="responsive"
      >
        <ModalHeader
          title="自定义标签体系"
          subtitle={
            hasTargetsTab && portfolioName
              ? `管理全局多维度标签，或配置「${portfolioName}」的标签目标占比`
              : "按地区、行业、策略等维度创建标签，用于持仓筛选与分布透视"
          }
          titleId={titleId}
          icon={<TagIcon className="h-5 w-5" />}
          onClose={onClose}
        />

        {hasTargetsTab && (
          <div className="border-b border-[#EEF0F4] bg-[#FAFBFD] px-4 py-2 sm:px-6">
            <div className="inline-flex rounded-xl bg-[#EFF1F5] p-0.5" role="tablist">
              <button
                type="button"
                role="tab"
                aria-selected={tab === "tags"}
                onClick={() => {
                  setTab("tags")
                  setErrorMsg("")
                }}
                className={cn(
                  "inline-flex items-center gap-1.5 rounded-[10px] px-3 py-1.5 text-xs font-medium transition-colors",
                  tab === "tags"
                    ? "bg-white text-[#14161A] shadow-xs"
                    : "text-[#5A6272] hover:text-[#14161A]"
                )}
              >
                <TagIcon className="h-3.5 w-3.5" />
                标签管理 ({tags.length})
              </button>
              <button
                type="button"
                role="tab"
                aria-selected={tab === "targets"}
                onClick={() => {
                  setTab("targets")
                  setErrorMsg("")
                }}
                className={cn(
                  "inline-flex items-center gap-1.5 rounded-[10px] px-3 py-1.5 text-xs font-medium transition-colors",
                  tab === "targets"
                    ? "bg-white text-[#14161A] shadow-xs"
                    : "text-[#5A6272] hover:text-[#14161A]"
                )}
              >
                <Target className="h-3.5 w-3.5" />
                目标占比
              </button>
            </div>
          </div>
        )}

        <div className="scrollbar-thin max-h-[65vh] space-y-4 overflow-y-auto px-4 py-4 sm:px-6">
          {errorMsg && (
            <div
              role="alert"
              className="rounded-xl border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-700"
            >
              {errorMsg}
            </div>
          )}

          {tab === "tags" ? (
            <>
              <form
                onSubmit={(e) => void handleCreate(e)}
                className="space-y-3 rounded-xl border border-[#EEF0F4] bg-[#FAFBFD] p-3.5"
              >
                <p className="text-xs font-semibold text-[#14161A]">新建标签</p>
                <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
                  <div className="space-y-1">
                    <label className={LABEL_CLASS} htmlFor="new-tag-name">
                      标签名称
                    </label>
                    <input
                      id="new-tag-name"
                      type="text"
                      value={newName}
                      onChange={(e) => setNewName(e.target.value)}
                      placeholder="例如：美股核心、AI算力"
                      maxLength={50}
                      className={cn(INPUT_COMPACT_CLASS, "w-full")}
                    />
                  </div>
                  <div className="space-y-1">
                    <label className={LABEL_CLASS} htmlFor="new-tag-group">
                      分组维度（可选）
                    </label>
                    <input
                      id="new-tag-group"
                      type="text"
                      value={newGroup}
                      onChange={(e) => setNewGroup(e.target.value)}
                      placeholder="留空为未分组"
                      maxLength={50}
                      className={cn(INPUT_COMPACT_CLASS, "w-full")}
                    />
                  </div>
                </div>

                <div className="flex flex-wrap items-center gap-1.5">
                  <span className="text-[11px] text-[#767E8F]">快捷分组：</span>
                  {existingGroups.slice(0, 8).map((grp) => (
                    <button
                      key={grp}
                      type="button"
                      onClick={() => setNewGroup(grp)}
                      className={cn(
                        "rounded-full border px-2 py-0.5 text-[11px] transition-colors",
                        newGroup === grp
                          ? "border-[#14161A] bg-[#14161A] text-white"
                          : "border-[#DCE0E8] bg-white text-[#5A6272] hover:border-[#BFC6D2]"
                      )}
                    >
                      {grp}
                    </button>
                  ))}
                  {newGroup && (
                    <button
                      type="button"
                      onClick={() => setNewGroup("")}
                      className="text-[11px] text-[#767E8F] underline-offset-2 hover:text-[#14161A] hover:underline"
                    >
                      清空
                    </button>
                  )}
                </div>

                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-1.5">
                    {TAG_COLOR_PRESETS.map((hex) => (
                      <button
                        key={hex}
                        type="button"
                        onClick={() => setNewColor(hex)}
                        aria-label={`选择颜色 ${hex}`}
                        aria-pressed={newColor.toUpperCase() === hex}
                        className={cn(
                          "h-5 w-5 rounded-full ring-1 ring-black/10 transition-transform",
                          newColor.toUpperCase() === hex &&
                            "scale-110 ring-2 ring-[#14161A] ring-offset-1"
                        )}
                        style={{ backgroundColor: hex }}
                      />
                    ))}
                    <input
                      type="text"
                      aria-label="自定义颜色"
                      value={newColor}
                      onChange={(e) => setNewColor(e.target.value)}
                      maxLength={7}
                      className={cn(INPUT_COMPACT_CLASS, "h-7 w-22 px-2 font-mono text-[11px]")}
                    />
                  </div>
                  <button
                    type="submit"
                    disabled={creating}
                    className={cn(BTN_PRIMARY, "h-8 px-3 text-xs")}
                  >
                    <Plus className="h-3.5 w-3.5" />
                    {creating ? "创建中..." : "添加标签"}
                  </button>
                </div>
              </form>

              {tags.length === 0 ? (
                <div className="rounded-xl border border-dashed border-[#DCE0E8] py-10 text-center text-xs text-[#9AA2B1]">
                  暂无标签，请在上方创建第一个标签。
                </div>
              ) : (
                <div className="space-y-3">
                  {groupedTags.map(([grp, list]) => (
                    <div key={grp || "__ungrouped__"} className="space-y-1.5">
                      <div className="flex items-center gap-2">
                        <span className="text-xs font-semibold text-[#4B5262]">
                          {groupLabel(grp)}
                        </span>
                        <span className={cn(BADGE_NEUTRAL, "text-[10px]")}>{list.length}</span>
                      </div>
                      <div className="divide-y divide-[#F1F3F6] overflow-hidden rounded-xl border border-[#EEF0F4] bg-white">
                        {list.map((tg) => {
                          const isEditing = editingId === tg.id
                          return (
                            <div
                              key={tg.id}
                              className="flex flex-wrap items-center justify-between gap-2 px-3 py-2.5"
                            >
                              {isEditing ? (
                                <div className="flex flex-1 flex-wrap items-center gap-2">
                                  <input
                                    type="text"
                                    aria-label="编辑标签名称"
                                    value={editName}
                                    onChange={(e) => setEditName(e.target.value)}
                                    maxLength={50}
                                    className={cn(INPUT_COMPACT_CLASS, "h-8 w-32 text-xs")}
                                  />
                                  <input
                                    type="text"
                                    aria-label="编辑分组"
                                    value={editGroup}
                                    onChange={(e) => setEditGroup(e.target.value)}
                                    placeholder="分组"
                                    maxLength={50}
                                    className={cn(INPUT_COMPACT_CLASS, "h-8 w-24 text-xs")}
                                  />
                                  <input
                                    type="text"
                                    aria-label="编辑颜色"
                                    value={editColor}
                                    onChange={(e) => setEditColor(e.target.value)}
                                    maxLength={7}
                                    className={cn(
                                      INPUT_COMPACT_CLASS,
                                      "h-8 w-22 font-mono text-xs"
                                    )}
                                  />
                                  <button
                                    type="button"
                                    disabled={savingEdit}
                                    onClick={() => void handleSaveEdit(tg.id)}
                                    aria-label="保存修改"
                                    className="inline-flex h-7 w-7 items-center justify-center rounded-lg bg-[#14161A] text-white hover:bg-[#2A2E37]"
                                  >
                                    <Check className="h-3.5 w-3.5" />
                                  </button>
                                  <button
                                    type="button"
                                    onClick={() => setEditingId(null)}
                                    aria-label="取消编辑"
                                    className="inline-flex h-7 w-7 items-center justify-center rounded-lg border border-[#DCE0E8] text-[#5A6272] hover:bg-[#F1F3F6]"
                                  >
                                    <X className="h-3.5 w-3.5" />
                                  </button>
                                </div>
                              ) : (
                                <>
                                  <div className="flex min-w-0 items-center gap-2">
                                    <span
                                      className="h-3 w-3 shrink-0 rounded-full ring-1 ring-black/10"
                                      style={{ backgroundColor: tg.color || "#4F46E5" }}
                                    />
                                    <span className="truncate text-sm font-medium text-[#14161A]">
                                      {tg.name}
                                    </span>
                                    <span className="shrink-0 text-[11px] text-[#9AA2B1]">
                                      {tg.holdingCount ?? 0} 项持仓
                                    </span>
                                  </div>
                                  <div className="flex items-center gap-1">
                                    <button
                                      type="button"
                                      onClick={() => startEdit(tg)}
                                      aria-label={`编辑标签 ${tg.name}`}
                                      className="inline-flex h-7 w-7 items-center justify-center rounded-lg text-[#5A6272] transition-colors hover:bg-[#F1F3F6] hover:text-[#14161A]"
                                    >
                                      <Pencil className="h-3.5 w-3.5" />
                                    </button>
                                    <button
                                      type="button"
                                      onClick={() => setDeletingTag(tg)}
                                      aria-label={`删除标签 ${tg.name}`}
                                      className="inline-flex h-7 w-7 items-center justify-center rounded-lg text-[#5A6272] transition-colors hover:bg-red-50 hover:text-red-600"
                                    >
                                      <Trash2 className="h-3.5 w-3.5" />
                                    </button>
                                  </div>
                                </>
                              )}
                            </div>
                          )
                        })}
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </>
          ) : (
            <div className="space-y-4">
              {tags.length === 0 ? (
                <div className="rounded-xl border border-dashed border-[#DCE0E8] py-10 text-center text-xs text-[#9AA2B1]">
                  请先在“标签管理”中创建标签后再设置目标占比。
                </div>
              ) : (
                groupedTags.map(([grp, list]) => {
                  const sum = list.reduce((acc, tg) => {
                    const v = Number((targetDraft[tg.id] ?? "").trim())
                    return Number.isFinite(v) && v > 0 ? acc + v : acc
                  }, 0)
                  const over100 = sum > 100.001
                  return (
                    <div key={grp || "__ungrouped__"} className="space-y-1.5">
                      <div className="flex items-center justify-between gap-2">
                        <span className="text-xs font-semibold text-[#4B5262]">
                          {groupLabel(grp)}
                        </span>
                        <span
                          className={cn(
                            "inline-flex items-center gap-1 font-mono text-[11px]",
                            over100 ? "font-medium text-amber-600" : "text-[#767E8F]"
                          )}
                        >
                          {over100 && <AlertTriangle className="h-3 w-3" />}
                          合计 {sum.toFixed(1)}%{over100 ? "（超过 100%）" : ""}
                        </span>
                      </div>
                      <div className="divide-y divide-[#F1F3F6] overflow-hidden rounded-xl border border-[#EEF0F4] bg-white">
                        {list.map((tg) => {
                          const actualWeight = weightByTagId.get(tg.id) ?? 0
                          return (
                            <div
                              key={tg.id}
                              className="flex items-center justify-between gap-3 px-3 py-2.5"
                            >
                              <div className="flex min-w-0 items-center gap-2">
                                <span
                                  className="h-2.5 w-2.5 shrink-0 rounded-full ring-1 ring-black/10"
                                  style={{ backgroundColor: tg.color || "#4F46E5" }}
                                />
                                <span className="truncate text-sm font-medium text-[#14161A]">
                                  {tg.name}
                                </span>
                                <span className="shrink-0 font-mono text-[11px] text-[#9AA2B1]">
                                  当前 {formatPercent(actualWeight)}
                                </span>
                              </div>
                              <div className="flex shrink-0 items-center gap-1">
                                <input
                                  type="number"
                                  min="0"
                                  max="100"
                                  step="0.5"
                                  aria-label={`${tg.name} 目标占比`}
                                  placeholder="不设"
                                  value={targetDraft[tg.id] ?? ""}
                                  onChange={(e) =>
                                    setTargetDraft((prev) => ({
                                      ...prev,
                                      [tg.id]: e.target.value,
                                    }))
                                  }
                                  className={cn(
                                    INPUT_COMPACT_CLASS,
                                    "h-8 w-20 px-2 text-right font-mono text-xs"
                                  )}
                                />
                                <span className="text-xs text-[#767E8F]">%</span>
                              </div>
                            </div>
                          )
                        })}
                      </div>
                    </div>
                  )
                })
              )}
            </div>
          )}
        </div>

        <ModalFooter>
          {tab === "targets" && tags.length > 0 ? (
            <>
              <button
                type="button"
                onClick={() => setTargetDraft({})}
                className={cn(BTN_SECONDARY, "mr-auto h-9 px-3 text-xs sm:h-8")}
              >
                清空全部
              </button>
              <button type="button" onClick={onClose} className={BTN_GHOST}>
                取消
              </button>
              <button
                type="button"
                disabled={savingTargets}
                onClick={() => void handleSaveTargets()}
                className={BTN_PRIMARY}
              >
                {savingTargets ? "保存中..." : "保存目标占比"}
              </button>
            </>
          ) : (
            <button type="button" onClick={onClose} className={BTN_SECONDARY}>
              完成
            </button>
          )}
        </ModalFooter>
      </Modal>

      {deletingTag && (
        <ConfirmDialog
          title="删除标签"
          message={`确定删除标签「${deletingTag.name}」吗？该操作会同步解除它与持仓的关联及目标占比配置。`}
          onConfirm={() => void handleConfirmDelete()}
          onCancel={() => setDeletingTag(null)}
        />
      )}
    </>
  )
}
