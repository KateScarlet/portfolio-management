import { FormEvent, useCallback, useEffect, useState } from "react"
import {
  AlertCircle,
  Building2,
  Check,
  LoaderCircle,
  Pencil,
  Plus,
  Save,
  Star,
  Trash2,
  WalletCards,
  X,
} from "lucide-react"
import * as api from "../api"
import { Account } from "../types"
import { cn } from "../utils"
import ConfirmDialog from "./ConfirmDialog"
import { Modal, ModalHeader } from "./ui/Modal"
import {
  BADGE_DIVIDEND,
  BADGE_NEUTRAL,
  BTN_GHOST,
  BTN_ICON,
  BTN_PRIMARY,
  INPUT_CLASS,
  LABEL_CLASS,
} from "./ui/styles"

interface Props {
  accounts: Account[]
  onClose: () => void
  onRefresh: () => void | Promise<void>
}

type PendingAction = string | null

export default function AccountManager({ accounts, onClose, onRefresh }: Props) {
  const [showCreate, setShowCreate] = useState(false)
  const [newName, setNewName] = useState("")
  const [newDesc, setNewDesc] = useState("")
  const [newBroker, setNewBroker] = useState("")
  const [editingId, setEditingId] = useState<string | null>(null)
  const [editName, setEditName] = useState("")
  const [editDesc, setEditDesc] = useState("")
  const [editBroker, setEditBroker] = useState("")
  const [error, setError] = useState("")
  const [pendingAction, setPendingAction] = useState<PendingAction>(null)
  const [deleteTarget, setDeleteTarget] = useState<Account | null>(null)

  const isBusy = pendingAction !== null

  const resetCreateForm = useCallback(() => {
    setNewName("")
    setNewDesc("")
    setNewBroker("")
    setError("")
  }, [])

  const closeDialog = useCallback(() => {
    if (isBusy || deleteTarget) return
    onClose()
  }, [deleteTarget, isBusy, onClose])

  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key !== "Escape" || isBusy || deleteTarget) return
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
    document.addEventListener("keydown", handleKeyDown)
    return () => document.removeEventListener("keydown", handleKeyDown)
  }, [closeDialog, deleteTarget, editingId, isBusy, resetCreateForm, showCreate])

  const handleCreate = async (event: FormEvent) => {
    event.preventDefault()
    const name = newName.trim()
    if (!name) {
      setError("请输入账户名称")
      return
    }

    setPendingAction("create")
    setError("")
    try {
      await api.createAccount({
        name,
        broker: newBroker.trim() || undefined,
        description: newDesc.trim() || undefined,
      })
      await onRefresh()
      resetCreateForm()
      setShowCreate(false)
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "创建账户失败")
    } finally {
      setPendingAction(null)
    }
  }

  const startEditing = (account: Account) => {
    setShowCreate(false)
    resetCreateForm()
    setEditingId(account.id)
    setEditName(account.name)
    setEditBroker(account.broker || "")
    setEditDesc(account.description || "")
  }

  const handleUpdate = async (event: FormEvent, id: string) => {
    event.preventDefault()
    const name = editName.trim()
    if (!name) {
      setError("账户名称不能为空")
      return
    }

    setPendingAction(id)
    setError("")
    try {
      await api.updateAccount(id, {
        name,
        broker: editBroker.trim(),
        description: editDesc.trim(),
      })
      await onRefresh()
      setEditingId(null)
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "保存账户失败")
    } finally {
      setPendingAction(null)
    }
  }

  const confirmDelete = async () => {
    if (!deleteTarget || isBusy) return
    setPendingAction("delete")
    setError("")
    try {
      await api.deleteAccount(deleteTarget.id)
      await onRefresh()
      setDeleteTarget(null)
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "删除账户失败")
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
      titleId="account-manager-title"
      maxWidthClass="max-w-2xl"
      backdropAlign="responsive"
      panelClassName="sm:max-h-[min(800px,90vh)]"
    >
      <ModalHeader
        title="管理账户"
        subtitle="按券商、银行或资产托管位置整理持仓"
        titleId="account-manager-title"
        icon={<WalletCards className="h-5 w-5" />}
        onClose={closeDialog}
        closeDisabled={isBusy}
        closeLabel="关闭账户管理"
      />

      <div className="scrollbar-thin flex min-h-0 flex-1 flex-col overflow-y-auto">
        <div className="flex flex-col gap-3 border-b border-[#EEF0F4] px-4 py-4 sm:flex-row sm:items-center sm:justify-between sm:px-6">
          <div>
            <p className="text-sm font-medium text-[#14161A]">{accounts.length} 个账户</p>
            <p className="mt-0.5 text-xs text-[#767E8F]">账户用于标记资产实际存放的位置</p>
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
            {showCreate ? "收起" : "新建账户"}
          </button>
        </div>

        {showCreate && (
          <form
            onSubmit={handleCreate}
            className="border-b border-[#E6E9EF] bg-[#FAFBFD] px-4 py-5 sm:px-6"
          >
            <div className="mb-4">
              <h3 className="text-sm font-semibold text-[#14161A]">创建资产账户</h3>
              <p className="mt-1 text-xs text-[#767E8F]">
                一个账户通常对应一个券商、银行或数字资产平台。
              </p>
            </div>
            <div className="grid gap-4 sm:grid-cols-2">
              <label className="block">
                <span className={cn(LABEL_CLASS, "mb-1.5")}>账户名称</span>
                <input
                  type="text"
                  value={newName}
                  onChange={(event) => setNewName(event.target.value)}
                  autoFocus
                  placeholder="例如：股票主账户"
                  className={INPUT_CLASS}
                />
              </label>
              <label className="block">
                <span className={cn(LABEL_CLASS, "mb-1.5")}>
                  券商 / 机构 <span className="font-normal text-[#9AA2B1]">（可选）</span>
                </span>
                <input
                  type="text"
                  value={newBroker}
                  onChange={(event) => setNewBroker(event.target.value)}
                  placeholder="例如：招商证券"
                  className={INPUT_CLASS}
                />
              </label>
              <label className="block sm:col-span-2">
                <span className={cn(LABEL_CLASS, "mb-1.5")}>
                  描述 <span className="font-normal text-[#9AA2B1]">（可选）</span>
                </span>
                <input
                  type="text"
                  value={newDesc}
                  onChange={(event) => setNewDesc(event.target.value)}
                  placeholder="补充账户用途或备注"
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
                {pendingAction === "create" ? "创建中" : "创建账户"}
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

          {accounts.length === 0 ? (
            <div className="flex flex-col items-center justify-center py-12 text-center">
              <div className="mb-3 flex h-11 w-11 items-center justify-center rounded-full bg-[#F1F3F6] text-[#767E8F]">
                <WalletCards className="h-5 w-5" />
              </div>
              <p className="text-sm font-medium text-[#374151]">暂无账户</p>
              <p className="mt-1 text-xs text-[#767E8F]">创建账户来整理不同平台中的资产</p>
            </div>
          ) : (
            <ul className="space-y-3">
              {accounts.map((account) => {
                const isEditing = editingId === account.id
                const isSaving = pendingAction === account.id
                return (
                  <li
                    key={account.id}
                    className={cn(
                      "rounded-xl border transition-colors",
                      isEditing
                        ? "border-[#BFC6D2] bg-[#FAFBFD]"
                        : "border-[#E6E9EF] bg-white hover:border-[#D5DAE3]"
                    )}
                  >
                    {isEditing ? (
                      <form
                        onSubmit={(event) => void handleUpdate(event, account.id)}
                        className="p-4"
                      >
                        <div className="mb-4 flex items-center justify-between">
                          <p className="flex items-center gap-2 text-sm font-semibold text-[#14161A]">
                            <Pencil className="h-4 w-4" /> 编辑账户
                          </p>
                          {account.isDefault && (
                            <span
                              className={cn(
                                BADGE_DIVIDEND,
                                "gap-1 rounded-full px-2.5 py-1 text-[11px]"
                              )}
                            >
                              <Star className="h-3 w-3" /> 默认账户
                            </span>
                          )}
                        </div>
                        <div className="grid gap-4 sm:grid-cols-2">
                          <label className="block">
                            <span className={cn(LABEL_CLASS, "mb-1.5")}>账户名称</span>
                            <input
                              type="text"
                              value={editName}
                              onChange={(event) => setEditName(event.target.value)}
                              autoFocus
                              className={INPUT_CLASS}
                            />
                          </label>
                          <label className="block">
                            <span className={cn(LABEL_CLASS, "mb-1.5")}>券商 / 机构</span>
                            <input
                              type="text"
                              value={editBroker}
                              onChange={(event) => setEditBroker(event.target.value)}
                              placeholder="未填写"
                              className={INPUT_CLASS}
                            />
                          </label>
                          <label className="block sm:col-span-2">
                            <span className={cn(LABEL_CLASS, "mb-1.5")}>
                              描述 <span className="font-normal text-[#9AA2B1]">（可选）</span>
                            </span>
                            <input
                              type="text"
                              value={editDesc}
                              onChange={(event) => setEditDesc(event.target.value)}
                              placeholder="补充账户用途或备注"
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
                            account.isDefault
                              ? "bg-amber-50 text-amber-700"
                              : "bg-[#F1F3F6] text-[#5A6272]"
                          )}
                        >
                          {account.isDefault ? (
                            <Star className="h-4 w-4" />
                          ) : (
                            <Building2 className="h-4 w-4" />
                          )}
                        </div>
                        <div className="min-w-0 flex-1">
                          <div className="flex min-w-0 items-center gap-2">
                            <span className="truncate text-sm font-semibold text-[#14161A]">
                              {account.name}
                            </span>
                            {account.isDefault && (
                              <span
                                className={cn(BADGE_DIVIDEND, "shrink-0 gap-1 rounded-full px-2")}
                              >
                                <Check className="h-3 w-3" /> 默认
                              </span>
                            )}
                            {account.broker && (
                              <span
                                className={cn(
                                  BADGE_NEUTRAL,
                                  "max-w-28 shrink rounded-full px-2 text-[10px]"
                                )}
                              >
                                {account.broker}
                              </span>
                            )}
                          </div>
                          <p className="mt-1 truncate text-xs text-[#767E8F]">
                            {account.description ||
                              (account.isDefault
                                ? "默认资产归集账户，不可删除"
                                : "尚未添加账户描述")}
                          </p>
                        </div>
                        <div className="flex shrink-0 items-center gap-1">
                          <button
                            type="button"
                            onClick={() => startEditing(account)}
                            disabled={isBusy}
                            className={BTN_ICON}
                            title={`编辑 ${account.name}`}
                            aria-label={`编辑 ${account.name}`}
                          >
                            <Pencil className="h-4 w-4" />
                          </button>
                          <button
                            type="button"
                            onClick={() => {
                              setError("")
                              setDeleteTarget(account)
                            }}
                            disabled={account.isDefault || isBusy}
                            className={cn(
                              BTN_ICON,
                              "text-[#9AA2B1] hover:bg-red-50 hover:text-red-600 disabled:hover:bg-transparent disabled:hover:text-[#9AA2B1]"
                            )}
                            title={account.isDefault ? "默认账户不能删除" : `删除 ${account.name}`}
                            aria-label={
                              account.isDefault ? "默认账户不能删除" : `删除 ${account.name}`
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
          title="删除账户"
          message={`确定删除“${deleteTarget.name}”吗？该账户中的持仓不会丢失，将自动迁移到默认账户。`}
          onConfirm={() => void confirmDelete()}
          onCancel={() => !isBusy && setDeleteTarget(null)}
        />
      )}
    </Modal>
  )
}
