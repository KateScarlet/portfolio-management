import { FormEvent, useCallback, useEffect, useState } from "react"
import {
  AlertCircle,
  Check,
  LoaderCircle,
  Pencil,
  PieChart,
  Plus,
  Save,
  Star,
  Trash2,
  X,
} from "lucide-react"
import * as api from "../api"
import { Portfolio } from "../types"
import { cn } from "../utils"
import ConfirmDialog from "./ConfirmDialog"
import { Modal, ModalHeader } from "./ui/Modal"
import {
  BADGE_DIVIDEND,
  BTN_GHOST,
  BTN_ICON,
  BTN_PRIMARY,
  INPUT_CLASS,
  LABEL_CLASS,
} from "./ui/styles"

interface Props {
  portfolios: Portfolio[]
  onClose: () => void
  onRefresh: () => void | Promise<void>
}

type PendingAction = string | null

export default function PortfolioManager({ portfolios, onClose, onRefresh }: Props) {
  const [showCreate, setShowCreate] = useState(false)
  const [newName, setNewName] = useState("")
  const [newDesc, setNewDesc] = useState("")
  const [editingId, setEditingId] = useState<string | null>(null)
  const [editName, setEditName] = useState("")
  const [editDesc, setEditDesc] = useState("")
  const [error, setError] = useState("")
  const [pendingAction, setPendingAction] = useState<PendingAction>(null)
  const [deleteTarget, setDeleteTarget] = useState<Portfolio | null>(null)

  const isBusy = pendingAction !== null

  const resetCreateForm = useCallback(() => {
    setNewName("")
    setNewDesc("")
    setError("")
  }, [])

  const closeDialog = useCallback(() => {
    if (isBusy || deleteTarget) return
    onClose()
  }, [deleteTarget, isBusy, onClose])

  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        if (isBusy || deleteTarget) return
        if (editingId) {
          setEditingId(null)
          setError("")
        } else if (showCreate) {
          setShowCreate(false)
          resetCreateForm()
        } else {
          closeDialog()
        }
      }
    }
    document.addEventListener("keydown", handleKeyDown)
    return () => document.removeEventListener("keydown", handleKeyDown)
  }, [closeDialog, deleteTarget, editingId, isBusy, resetCreateForm, showCreate])

  const handleCreate = async (event: FormEvent) => {
    event.preventDefault()
    const name = newName.trim()
    if (!name) {
      setError("请输入投资组合名称")
      return
    }

    setPendingAction("create")
    setError("")
    try {
      await api.createPortfolio(name, newDesc.trim() || undefined)
      await onRefresh()
      resetCreateForm()
      setShowCreate(false)
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "创建投资组合失败")
    } finally {
      setPendingAction(null)
    }
  }

  const startEditing = (portfolio: Portfolio) => {
    setShowCreate(false)
    resetCreateForm()
    setEditingId(portfolio.id)
    setEditName(portfolio.name)
    setEditDesc(portfolio.description || "")
  }

  const handleUpdate = async (event: FormEvent, id: string) => {
    event.preventDefault()
    const name = editName.trim()
    if (!name) {
      setError("投资组合名称不能为空")
      return
    }

    setPendingAction(id)
    setError("")
    try {
      await api.updatePortfolio(id, {
        name,
        description: editDesc.trim(),
      })
      await onRefresh()
      setEditingId(null)
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "保存投资组合失败")
    } finally {
      setPendingAction(null)
    }
  }

  const confirmDelete = async () => {
    if (!deleteTarget || isBusy) return
    setPendingAction("delete")
    setError("")
    try {
      await api.deletePortfolio(deleteTarget.id)
      await onRefresh()
      setDeleteTarget(null)
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "删除投资组合失败")
      setDeleteTarget(null)
    } finally {
      setPendingAction(null)
    }
  }

  return (
    <Modal
      onClose={closeDialog}
      closeDisabled={isBusy || Boolean(deleteTarget)}
      escapeEnabled={false}
      titleId="portfolio-manager-title"
      maxWidthClass="max-w-2xl"
      backdropAlign="responsive"
      panelClassName="sm:max-h-[min(780px,90vh)]"
    >
      <ModalHeader
        title="管理投资组合"
        subtitle="创建并整理不同投资目标下的资产"
        titleId="portfolio-manager-title"
        icon={<PieChart className="h-5 w-5" />}
        onClose={closeDialog}
        closeDisabled={isBusy}
        closeLabel="关闭投资组合管理"
      />

      <div className="scrollbar-thin flex min-h-0 flex-1 flex-col overflow-y-auto">
        <div className="flex flex-col gap-3 border-b border-[#EEF0F4] px-4 py-4 sm:flex-row sm:items-center sm:justify-between sm:px-6">
          <div>
            <p className="text-sm font-medium text-[#14161A]">{portfolios.length} 个投资组合</p>
            <p className="mt-0.5 text-xs text-[#767E8F]">默认组合用于承接你的初始数据</p>
          </div>
          <button
            type="button"
            onClick={() => {
              setShowCreate((current) => !current)
              setEditingId(null)
              resetCreateForm()
            }}
            disabled={isBusy}
            className={cn(BTN_PRIMARY, "w-full sm:w-auto")}
          >
            {showCreate ? <X className="h-4 w-4" /> : <Plus className="h-4 w-4" />}
            {showCreate ? "收起" : "新建组合"}
          </button>
        </div>

        {showCreate && (
          <form
            onSubmit={handleCreate}
            className="border-b border-[#E6E9EF] bg-[#FAFBFD] px-4 py-5 sm:px-6"
          >
            <div className="mb-4">
              <h3 className="text-sm font-semibold text-[#14161A]">创建投资组合</h3>
              <p className="mt-1 text-xs text-[#767E8F]">
                可按投资目标、风险策略或家庭成员划分资产。
              </p>
            </div>
            <div className="grid gap-4 sm:grid-cols-2">
              <label className="block">
                <span className={cn(LABEL_CLASS, "mb-1.5")}>组合名称</span>
                <input
                  type="text"
                  value={newName}
                  onChange={(event) => setNewName(event.target.value)}
                  autoFocus
                  placeholder="例如：长期养老"
                  className={INPUT_CLASS}
                />
              </label>
              <label className="block">
                <span className={cn(LABEL_CLASS, "mb-1.5")}>
                  描述 <span className="font-normal text-[#9AA2B1]">（可选）</span>
                </span>
                <input
                  type="text"
                  value={newDesc}
                  onChange={(event) => setNewDesc(event.target.value)}
                  placeholder="记录目标或策略"
                  className={INPUT_CLASS}
                />
              </label>
            </div>
            {error && (
              <p role="alert" className="mt-3 flex items-center gap-2 text-xs text-red-600">
                <AlertCircle className="h-4 w-4 shrink-0" />
                {error}
              </p>
            )}
            <div className="mt-4 flex justify-end gap-2">
              <button
                type="button"
                onClick={() => {
                  setShowCreate(false)
                  resetCreateForm()
                }}
                disabled={isBusy}
                className={BTN_GHOST}
              >
                取消
              </button>
              <button
                type="submit"
                disabled={isBusy || !newName.trim()}
                className={cn(BTN_PRIMARY, "min-w-24")}
              >
                {pendingAction === "create" && <LoaderCircle className="h-4 w-4 animate-spin" />}
                {pendingAction === "create" ? "创建中" : "创建组合"}
              </button>
            </div>
          </form>
        )}

        <div className="px-4 py-5 pb-[calc(1.25rem+env(safe-area-inset-bottom))] sm:px-6 sm:pb-5">
          {error && !showCreate && !editingId && (
            <div
              role="alert"
              className="mb-4 flex items-center gap-2 rounded-xl border border-red-200/70 bg-red-50 px-3.5 py-2.5 text-xs text-red-700"
            >
              <AlertCircle className="h-4 w-4 shrink-0" />
              {error}
            </div>
          )}

          {portfolios.length === 0 ? (
            <div className="flex flex-col items-center justify-center py-12 text-center">
              <div className="mb-3 flex h-11 w-11 items-center justify-center rounded-full bg-[#F1F3F6] text-[#767E8F]">
                <PieChart className="h-5 w-5" />
              </div>
              <p className="text-sm font-medium text-[#374151]">暂无投资组合</p>
              <p className="mt-1 text-xs text-[#767E8F]">创建一个组合来开始记录资产</p>
            </div>
          ) : (
            <ul className="space-y-3">
              {portfolios.map((portfolio) => {
                const isEditing = editingId === portfolio.id
                const isSaving = pendingAction === portfolio.id
                return (
                  <li
                    key={portfolio.id}
                    className={cn(
                      "rounded-xl border transition-colors",
                      isEditing
                        ? "border-[#BFC6D2] bg-[#FAFBFD]"
                        : "border-[#E6E9EF] bg-white hover:border-[#D5DAE3]"
                    )}
                  >
                    {isEditing ? (
                      <form
                        onSubmit={(event) => void handleUpdate(event, portfolio.id)}
                        className="p-4"
                      >
                        <div className="mb-4 flex items-center justify-between">
                          <p className="flex items-center gap-2 text-sm font-semibold text-[#14161A]">
                            <Pencil className="h-4 w-4" /> 编辑组合
                          </p>
                          {portfolio.isDefault && (
                            <span
                              className={cn(
                                BADGE_DIVIDEND,
                                "gap-1 rounded-full px-2.5 py-1 text-[11px]"
                              )}
                            >
                              <Star className="h-3 w-3" /> 默认组合
                            </span>
                          )}
                        </div>
                        <div className="grid gap-4 sm:grid-cols-2">
                          <label className="block">
                            <span className={cn(LABEL_CLASS, "mb-1.5")}>组合名称</span>
                            <input
                              type="text"
                              value={editName}
                              onChange={(event) => setEditName(event.target.value)}
                              autoFocus
                              className={INPUT_CLASS}
                            />
                          </label>
                          <label className="block">
                            <span className={cn(LABEL_CLASS, "mb-1.5")}>
                              描述 <span className="font-normal text-[#9AA2B1]">（可选）</span>
                            </span>
                            <input
                              type="text"
                              value={editDesc}
                              onChange={(event) => setEditDesc(event.target.value)}
                              placeholder="记录目标或策略"
                              className={INPUT_CLASS}
                            />
                          </label>
                        </div>
                        {error && (
                          <p
                            role="alert"
                            className="mt-3 flex items-center gap-2 text-xs text-red-600"
                          >
                            <AlertCircle className="h-4 w-4 shrink-0" />
                            {error}
                          </p>
                        )}
                        <div className="mt-4 flex justify-end gap-2">
                          <button
                            type="button"
                            onClick={() => {
                              setEditingId(null)
                              setError("")
                            }}
                            disabled={isBusy}
                            className={BTN_GHOST}
                          >
                            取消
                          </button>
                          <button
                            type="submit"
                            disabled={isBusy || !editName.trim()}
                            className={cn(BTN_PRIMARY, "min-w-20")}
                          >
                            {isSaving ? (
                              <LoaderCircle className="h-4 w-4 animate-spin" />
                            ) : (
                              <Save className="h-4 w-4" />
                            )}
                            {isSaving ? "保存中" : "保存"}
                          </button>
                        </div>
                      </form>
                    ) : (
                      <div className="flex items-center gap-3 p-4">
                        <div
                          className={cn(
                            "flex h-10 w-10 shrink-0 items-center justify-center rounded-xl",
                            portfolio.isDefault
                              ? "bg-amber-50 text-amber-700"
                              : "bg-[#F1F3F6] text-[#5A6272]"
                          )}
                        >
                          {portfolio.isDefault ? (
                            <Star className="h-4 w-4" />
                          ) : (
                            <PieChart className="h-4 w-4" />
                          )}
                        </div>
                        <div className="min-w-0 flex-1">
                          <div className="flex min-w-0 items-center gap-2">
                            <span className="truncate text-sm font-semibold text-[#14161A]">
                              {portfolio.name}
                            </span>
                            {portfolio.isDefault && (
                              <span
                                className={cn(BADGE_DIVIDEND, "shrink-0 gap-1 rounded-full px-2")}
                              >
                                <Check className="h-3 w-3" /> 默认
                              </span>
                            )}
                          </div>
                          <p className="mt-1 truncate text-xs text-[#767E8F]">
                            {portfolio.description ||
                              (portfolio.isDefault
                                ? "系统默认投资组合，不可删除"
                                : "尚未添加组合描述")}
                          </p>
                        </div>
                        <div className="flex shrink-0 items-center gap-1">
                          <button
                            type="button"
                            onClick={() => startEditing(portfolio)}
                            disabled={isBusy}
                            className={BTN_ICON}
                            title={`编辑 ${portfolio.name}`}
                            aria-label={`编辑 ${portfolio.name}`}
                          >
                            <Pencil className="h-4 w-4" />
                          </button>
                          <button
                            type="button"
                            onClick={() => {
                              setError("")
                              setDeleteTarget(portfolio)
                            }}
                            disabled={portfolio.isDefault || isBusy}
                            className={cn(
                              BTN_ICON,
                              "text-[#9AA2B1] hover:bg-red-50 hover:text-red-600 disabled:hover:bg-transparent disabled:hover:text-[#9AA2B1]"
                            )}
                            title={
                              portfolio.isDefault ? "默认组合不能删除" : `删除 ${portfolio.name}`
                            }
                            aria-label={
                              portfolio.isDefault ? "默认组合不能删除" : `删除 ${portfolio.name}`
                            }
                          >
                            <Trash2 className="h-4 w-4" />
                          </button>
                        </div>
                      </div>
                    )}
                  </li>
                )
              })}
            </ul>
          )}
        </div>
      </div>

      {deleteTarget && (
        <ConfirmDialog
          title="删除投资组合"
          message={`确定删除“${deleteTarget.name}”吗？其中的持仓、资金流水、分红和历史记录都会被永久删除，此操作不可撤销。`}
          onConfirm={() => void confirmDelete()}
          onCancel={() => !isBusy && setDeleteTarget(null)}
        />
      )}
    </Modal>
  )
}
