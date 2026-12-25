import { useCallback, useEffect, useState } from "react"
import { AlertCircle, CheckCircle2, Plus, WalletCards, X } from "lucide-react"
import * as api from "../api"
import type { Account, AccountProvider, Portfolio } from "../types"
import { cn } from "../utils"
import ConfirmDialog from "./ConfirmDialog"
import AccountCreateForm from "./accounts/AccountCreateForm"
import AccountEditForm from "./accounts/AccountEditForm"
import AccountListItem from "./accounts/AccountListItem"
import { Modal, ModalHeader } from "./ui/Modal"
import { BTN_PRIMARY } from "./ui/styles"

interface Props {
  accounts: Account[]
  portfolios?: Portfolio[]
  onClose: () => void
  onRefresh: () => void | Promise<void>
}

export default function AccountManager({ accounts, portfolios = [], onClose, onRefresh }: Props) {
  const [providers, setProviders] = useState<AccountProvider[]>([])
  const [showCreate, setShowCreate] = useState(false)
  const [editingId, setEditingId] = useState<string | null>(null)
  const [error, setError] = useState("")
  const [notice, setNotice] = useState("")
  const [pendingAction, setPendingAction] = useState<string | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<Account | null>(null)
  const [convertTarget, setConvertTarget] = useState<Account | null>(null)

  const isBusy = pendingAction !== null

  useEffect(() => {
    let active = true
    if (typeof api.fetchAccountProviders === "function") {
      api
        .fetchAccountProviders()
        .then((list) => {
          if (!active || !Array.isArray(list)) return
          setProviders(list)
        })
        .catch(() => {
          // Non-fatal in environments or tests without providers endpoint
        })
    }
    return () => {
      active = false
    }
  }, [])

  const closeDialog = useCallback(() => {
    if (isBusy || deleteTarget || convertTarget) return
    onClose()
  }, [convertTarget, deleteTarget, isBusy, onClose])

  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key !== "Escape" || isBusy || deleteTarget || convertTarget) return
      if (editingId) {
        setEditingId(null)
        setError("")
        setNotice("")
      } else if (showCreate) {
        setShowCreate(false)
        setError("")
        setNotice("")
      } else {
        closeDialog()
      }
    }
    document.addEventListener("keydown", handleKeyDown)
    return () => document.removeEventListener("keydown", handleKeyDown)
  }, [closeDialog, convertTarget, deleteTarget, editingId, isBusy, showCreate])

  const handleTriggerSync = async (account: Account) => {
    setPendingAction(`sync:${account.id}`)
    setError("")
    setNotice("")
    try {
      const res = await api.triggerAccountSync(account.id)
      const extras: string[] = []
      if (res.result.tradesAdded) extras.push(`成交 ${res.result.tradesAdded} 笔`)
      if (res.result.dividendsAdded) extras.push(`分红 ${res.result.dividendsAdded} 笔`)
      const suffix = extras.length ? `（${extras.join("，")}）` : ""
      if (res.result.warnings && res.result.warnings.length > 0) {
        setNotice(
          `“${account.name}”部分同步完成：新增 ${res.result.created}，更新 ${res.result.updated}，清零 ${res.result.cleared}${suffix}`
        )
        setError(`部分接口同步失败：${res.result.warnings.join("；")}`)
      } else {
        setNotice(
          `“${account.name}”同步完成：新增 ${res.result.created}，更新 ${res.result.updated}，清零 ${res.result.cleared}${suffix}`
        )
      }
      await onRefresh()
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "同步失败")
      await onRefresh()
    } finally {
      setPendingAction(null)
    }
  }

  const handleTestAccount = async (account: Account) => {
    setPendingAction(`test:${account.id}`)
    setError("")
    setNotice("")
    try {
      const res = await api.testAccountSync(account.id)
      setNotice(`“${account.name}”${res.message || "连接测试成功"}`)
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "连接测试失败")
    } finally {
      setPendingAction(null)
    }
  }

  const confirmConvertToManual = async () => {
    if (!convertTarget || isBusy) return
    setPendingAction(`convert:${convertTarget.id}`)
    setError("")
    setNotice("")
    try {
      await api.convertAccountToManual(convertTarget.id)
      await onRefresh()
      setNotice(`“${convertTarget.name}”已解除 API 托管并转为手工账户`)
      setConvertTarget(null)
      setEditingId(null)
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "转换失败")
      setConvertTarget(null)
    } finally {
      setPendingAction(null)
    }
  }

  const confirmDelete = async () => {
    if (!deleteTarget || isBusy) return
    setPendingAction("delete")
    setError("")
    setNotice("")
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

  const apiAccountCount = accounts.filter((a) => a.managementType === "api").length
  const manualAccountCount = accounts.length - apiAccountCount

  return (
    <Modal
      onClose={closeDialog}
      closeDisabled={isBusy || Boolean(deleteTarget) || Boolean(convertTarget)}
      escapeEnabled={false}
      titleId="account-manager-title"
      maxWidthClass="max-w-2xl"
      backdropAlign="responsive"
      panelClassName="sm:max-h-[min(820px,90vh)]"
    >
      <ModalHeader
        title="管理账户"
        subtitle="区分手工记账账户与 API 自动同步账户"
        titleId="account-manager-title"
        icon={<WalletCards className="h-5 w-5" />}
        onClose={closeDialog}
        closeDisabled={isBusy}
        closeLabel="关闭账户管理"
      />

      <div className="scrollbar-thin flex min-h-0 flex-1 flex-col overflow-y-auto">
        <div className="flex flex-col gap-3 border-b border-[#EEF0F4] px-4 py-4 sm:flex-row sm:items-center sm:justify-between sm:px-6">
          <div>
            <p className="text-sm font-medium text-[#14161A]">
              {accounts.length} 个账户
              {apiAccountCount > 0 && (
                <span className="ml-2 text-xs font-normal text-[#767E8F]">
                  （手工 {manualAccountCount} · API {apiAccountCount}）
                </span>
              )}
            </p>
            <p className="mt-0.5 text-xs text-[#767E8F]">
              API 托管账户由外部平台自动同步，持仓与交易记录默认只读保护
            </p>
          </div>
          <button
            type="button"
            onClick={() => {
              setShowCreate((current) => !current)
              setEditingId(null)
              setError("")
              setNotice("")
            }}
            disabled={isBusy}
            className={cn(BTN_PRIMARY, "w-full sm:w-auto")}
          >
            {showCreate ? <X className="h-4 w-4" /> : <Plus className="h-4 w-4" />}
            {showCreate ? "收起" : "新建账户"}
          </button>
        </div>

        {showCreate && (
          <AccountCreateForm
            providers={providers}
            portfolios={portfolios}
            pendingAction={pendingAction}
            setPendingAction={setPendingAction}
            error={error}
            setError={setError}
            notice={notice}
            setNotice={setNotice}
            onCreated={async () => {
              await onRefresh()
              setError("")
              setNotice("")
              setShowCreate(false)
            }}
            onCancel={() => {
              setShowCreate(false)
              setError("")
              setNotice("")
            }}
          />
        )}

        <div className="px-4 py-5 pb-[calc(1.25rem+env(safe-area-inset-bottom))] sm:px-6 sm:pb-5">
          {notice && !showCreate && !editingId && (
            <div className="mb-4 flex items-center gap-2 rounded-xl border border-emerald-200/70 bg-emerald-50 px-3.5 py-2.5 text-xs text-emerald-700">
              <CheckCircle2 className="h-4 w-4 shrink-0" />
              {notice}
            </div>
          )}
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
                const isAPI = account.managementType === "api"
                const isSyncing =
                  pendingAction === `sync:${account.id}` || account.syncConfig?.status === "syncing"

                return (
                  <li
                    key={account.id}
                    className={cn(
                      "rounded-xl border transition-colors",
                      isEditing
                        ? "border-[#BFC6D2] bg-[#FAFBFD]"
                        : isAPI
                          ? "border-indigo-200/80 bg-white hover:border-indigo-300"
                          : "border-[#E6E9EF] bg-white hover:border-[#D5DAE3]"
                    )}
                  >
                    {isEditing ? (
                      <AccountEditForm
                        key={account.id}
                        account={account}
                        providers={providers}
                        portfolios={portfolios}
                        pendingAction={pendingAction}
                        setPendingAction={setPendingAction}
                        error={error}
                        setError={setError}
                        setNotice={setNotice}
                        onRefresh={onRefresh}
                        onSaved={() => setEditingId(null)}
                        onCancel={() => {
                          setEditingId(null)
                          setError("")
                        }}
                        onRequestConvertToManual={(target) => setConvertTarget(target)}
                      />
                    ) : (
                      <AccountListItem
                        account={account}
                        isBusy={isBusy}
                        isTesting={pendingAction === `test:${account.id}`}
                        isSyncing={isSyncing}
                        onTest={(target) => void handleTestAccount(target)}
                        onSync={(target) => void handleTriggerSync(target)}
                        onEdit={(target) => {
                          setShowCreate(false)
                          setEditingId(target.id)
                          setError("")
                          setNotice("")
                        }}
                        onDelete={(target) => {
                          setError("")
                          setDeleteTarget(target)
                        }}
                      />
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
          message={
            deleteTarget.managementType === "api"
              ? `确定删除 API 托管账户“${deleteTarget.name}”吗？该账户的同步凭证和已同步持仓将被一并清除。`
              : `确定删除“${deleteTarget.name}”吗？该账户中的持仓不会丢失，将自动迁移到默认账户。`
          }
          onConfirm={() => void confirmDelete()}
          onCancel={() => !isBusy && setDeleteTarget(null)}
        />
      )}

      {convertTarget && (
        <ConfirmDialog
          title="解除 API 托管"
          message={`确定将“${convertTarget.name}”转为手工账户吗？系统将清除已保存的 API 凭证并停止定时同步，现有持仓数据将保留并允许手工编辑。`}
          onConfirm={() => void confirmConvertToManual()}
          onCancel={() => !isBusy && setConvertTarget(null)}
        />
      )}
    </Modal>
  )
}
