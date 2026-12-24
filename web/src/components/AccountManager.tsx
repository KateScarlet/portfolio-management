import { FormEvent, useCallback, useEffect, useState } from "react"
import {
  AlertCircle,
  Building2,
  Check,
  CheckCircle2,
  Cloud,
  KeyRound,
  LoaderCircle,
  Pencil,
  PlugZap,
  Plus,
  RefreshCw,
  Save,
  Star,
  Trash2,
  Unlink,
  WalletCards,
  X,
} from "lucide-react"
import * as api from "../api"
import {
  Account,
  AccountManagementType,
  AccountProvider,
  AccountSyncMode,
  Portfolio,
} from "../types"
import { cn } from "../utils"
import ConfirmDialog from "./ConfirmDialog"
import { Modal, ModalHeader } from "./ui/Modal"
import {
  BADGE_DIVIDEND,
  BADGE_NEUTRAL,
  BTN_GHOST,
  BTN_ICON,
  BTN_PRIMARY,
  BTN_SECONDARY,
  INPUT_CLASS,
  LABEL_CLASS,
} from "./ui/styles"

interface Props {
  accounts: Account[]
  portfolios?: Portfolio[]
  onClose: () => void
  onRefresh: () => void | Promise<void>
}

type PendingAction = string | null

function formatSyncTime(ts?: string) {
  if (!ts) return "尚未同步"
  const d = new Date(ts)
  if (Number.isNaN(d.getTime())) return "尚未同步"
  return d.toLocaleString("zh-CN", {
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  })
}

export default function AccountManager({ accounts, portfolios = [], onClose, onRefresh }: Props) {
  const [providers, setProviders] = useState<AccountProvider[]>([])
  const [showCreate, setShowCreate] = useState(false)
  const [newManagementType, setNewManagementType] = useState<AccountManagementType>("manual")
  const [newName, setNewName] = useState("")
  const [newDesc, setNewDesc] = useState("")
  const [newBroker, setNewBroker] = useState("")
  const [newProvider, setNewProvider] = useState("binance")
  const [newTargetPortfolioId, setNewTargetPortfolioId] = useState(
    () => portfolios.find((p) => p.isDefault)?.id || portfolios[0]?.id || ""
  )
  const [newCredentials, setNewCredentials] = useState<Record<string, string>>({})
  const [newOAuthCallback, setNewOAuthCallback] = useState("")
  const [newOAuthSessionId, setNewOAuthSessionId] = useState("")
  const [newSyncMode, setNewSyncMode] = useState<AccountSyncMode>("transactions")
  const [newSyncInterval, setNewSyncInterval] = useState("60")
  const [newSyncEnabled, setNewSyncEnabled] = useState(true)

  const [editingId, setEditingId] = useState<string | null>(null)
  const [editName, setEditName] = useState("")
  const [editDesc, setEditDesc] = useState("")
  const [editBroker, setEditBroker] = useState("")
  const [editTargetPortfolioId, setEditTargetPortfolioId] = useState("")
  const [editCredentials, setEditCredentials] = useState<Record<string, string>>({})
  const [editOAuthCallback, setEditOAuthCallback] = useState("")
  const [editOAuthSessionId, setEditOAuthSessionId] = useState("")
  const [editSyncMode, setEditSyncMode] = useState<AccountSyncMode>("snapshot")
  const [editSyncInterval, setEditSyncInterval] = useState("60")
  const [editSyncEnabled, setEditSyncEnabled] = useState(true)

  const [error, setError] = useState("")
  const [notice, setNotice] = useState("")
  const [pendingAction, setPendingAction] = useState<PendingAction>(null)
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
          if (list.length > 0) {
            setNewProvider((prev) => (list.some((p) => p.id === prev) ? prev : list[0].id))
          }
        })
        .catch(() => {
          // Non-fatal in environments or tests without providers endpoint
        })
    }
    return () => {
      active = false
    }
  }, [])

  const selectedCreateProvider = providers.find((p) => p.id === newProvider) || providers[0]

  const resetCreateForm = useCallback(() => {
    setNewManagementType("manual")
    setNewName("")
    setNewDesc("")
    setNewBroker("")
    setNewCredentials({})
    setNewOAuthCallback("")
    setNewOAuthSessionId("")
    setNewSyncMode(selectedCreateProvider?.defaultSyncMode || "transactions")
    setNewSyncInterval("60")
    setNewSyncEnabled(true)
    setNewTargetPortfolioId(portfolios.find((p) => p.isDefault)?.id || portfolios[0]?.id || "")
    setError("")
    setNotice("")
  }, [portfolios, selectedCreateProvider])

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
        resetCreateForm()
      } else {
        closeDialog()
      }
    }
    document.addEventListener("keydown", handleKeyDown)
    return () => document.removeEventListener("keydown", handleKeyDown)
  }, [closeDialog, convertTarget, deleteTarget, editingId, isBusy, resetCreateForm, showCreate])

  const handleTestCreateCredentials = async () => {
    if (!selectedCreateProvider) return
    setPendingAction("test-create")
    setError("")
    setNotice("")
    try {
      const res = await api.testProviderCredentials({
        provider: selectedCreateProvider.id,
        credentials: newCredentials,
      })
      if (res.credentials) {
        setNewCredentials(res.credentials)
      }
      setNotice(res.message || "连接测试成功")
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "连接测试失败")
    } finally {
      setPendingAction(null)
    }
  }

  const handleOpenOAuthURL = async (
    providerId: string,
    credentials: Record<string, string>,
    accountId?: string
  ) => {
    setPendingAction(accountId ? `oauth-url:${accountId}` : "oauth-url-create")
    setError("")
    setNotice("")
    try {
      const res = await api.buildProviderOAuthURL({
        provider: providerId,
        accountId,
        credentials,
      })
      window.open(res.authUrl, "_blank", "noopener,noreferrer")
      if (res.oauthFlow === "scan" || res.sessionId) {
        const sid = res.sessionId || ""
        if (accountId) {
          setEditOAuthSessionId(sid)
        } else {
          setNewOAuthSessionId(sid)
        }
        setNotice(
          "已打开扫码授权页面，请使用手机 App 扫码并在手机端确认授权，完成后点击「2. 我已扫码确认，获取 Token」"
        )
      } else {
        setNotice(
          "已打开授权页面，完成登录后请将浏览器跳转后的完整回调 URL 粘贴到下方输入框并换取 Token"
        )
      }
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "生成 OAuth 授权链接失败")
    } finally {
      setPendingAction(null)
    }
  }

  const handleExchangeCreateOAuth = async () => {
    if (!selectedCreateProvider) return
    const isScan = selectedCreateProvider.oauthFlow === "scan"
    const codeOrSession = isScan ? newOAuthSessionId.trim() : newOAuthCallback.trim()
    if (!codeOrSession) {
      setError(
        isScan ? "请先点击「1. 打开扫码授权页」并完成手机端确认" : "请先粘贴浏览器回调 URL 或授权码"
      )
      return
    }
    setPendingAction("oauth-exchange-create")
    setError("")
    setNotice("")
    try {
      const res = await api.exchangeProviderOAuthCode({
        provider: selectedCreateProvider.id,
        credentials: newCredentials,
        callbackUrl: codeOrSession,
        sessionId: isScan ? codeOrSession : undefined,
      })
      if (res.credentials) {
        setNewCredentials(res.credentials)
      }
      setNewOAuthCallback("")
      setNewOAuthSessionId("")
      setNotice(res.message || "OAuth Token 获取成功，已自动填入授权凭证")
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "换取 OAuth Token 失败")
    } finally {
      setPendingAction(null)
    }
  }

  const handleExchangeEditOAuth = async (account: Account) => {
    if (!account.syncConfig?.provider) return
    const providerMeta = providers.find((p) => p.id === account.syncConfig?.provider)
    const isScan = providerMeta?.oauthFlow === "scan"
    const codeOrSession = isScan ? editOAuthSessionId.trim() : editOAuthCallback.trim()
    if (!codeOrSession) {
      setError(
        isScan ? "请先点击「1. 打开扫码授权页」并完成手机端确认" : "请先粘贴浏览器回调 URL 或授权码"
      )
      return
    }
    setPendingAction(`oauth-exchange:${account.id}`)
    setError("")
    setNotice("")
    try {
      const nonEmptyCreds: Record<string, string> = {}
      for (const [k, v] of Object.entries(editCredentials)) {
        if (v.trim()) nonEmptyCreds[k] = v.trim()
      }
      const res = await api.exchangeProviderOAuthCode({
        provider: account.syncConfig.provider,
        accountId: account.id,
        credentials: nonEmptyCreds,
        callbackUrl: codeOrSession,
        sessionId: isScan ? codeOrSession : undefined,
      })
      setEditOAuthCallback("")
      setEditOAuthSessionId("")
      setNotice(res.message || "OAuth 授权已更新并保存")
      await onRefresh()
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "更新 OAuth 授权失败")
    } finally {
      setPendingAction(null)
    }
  }

  const handleCreate = async (event: FormEvent) => {
    event.preventDefault()
    const name = newName.trim()
    if (!name) {
      setError("请输入账户名称")
      return
    }

    setPendingAction("create")
    setError("")
    setNotice("")
    try {
      if (newManagementType === "api") {
        const providerId = selectedCreateProvider?.id || newProvider
        const interval = Math.max(0, Number.parseInt(newSyncInterval || "0", 10) || 0)
        await api.createAccount({
          name,
          broker: newBroker.trim() || selectedCreateProvider?.displayName || undefined,
          description: newDesc.trim() || undefined,
          managementType: "api",
          syncConfig: {
            provider: providerId,
            targetPortfolioId: newTargetPortfolioId || undefined,
            credentials: newCredentials,
            syncMode: newSyncMode || selectedCreateProvider?.defaultSyncMode || "transactions",
            syncIntervalMinutes: interval,
            enabled: newSyncEnabled,
          },
        })
      } else {
        await api.createAccount({
          name,
          broker: newBroker.trim() || undefined,
          description: newDesc.trim() || undefined,
        })
      }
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
    setEditTargetPortfolioId(
      account.syncConfig?.targetPortfolioId ||
        portfolios.find((p) => p.isDefault)?.id ||
        portfolios[0]?.id ||
        ""
    )
    setEditCredentials({})
    setEditOAuthCallback("")
    setEditOAuthSessionId("")
    setEditSyncMode(account.syncConfig?.syncMode || "snapshot")
    setEditSyncInterval(String(account.syncConfig?.syncIntervalMinutes ?? 60))
    setEditSyncEnabled(account.syncConfig?.enabled ?? true)
  }

  const handleUpdate = async (event: FormEvent, account: Account) => {
    event.preventDefault()
    const name = editName.trim()
    if (!name) {
      setError("账户名称不能为空")
      return
    }

    setPendingAction(account.id)
    setError("")
    setNotice("")
    try {
      const payload: Parameters<typeof api.updateAccount>[1] = {
        name,
        broker: editBroker.trim(),
        description: editDesc.trim(),
      }
      if (account.managementType === "api") {
        const nonEmptyCreds: Record<string, string> = {}
        for (const [k, v] of Object.entries(editCredentials)) {
          if (v.trim()) nonEmptyCreds[k] = v.trim()
        }
        payload.syncConfig = {
          targetPortfolioId: editTargetPortfolioId || undefined,
          syncMode: editSyncMode || undefined,
          syncIntervalMinutes: Math.max(0, Number.parseInt(editSyncInterval || "0", 10) || 0),
          enabled: editSyncEnabled,
          ...(Object.keys(nonEmptyCreds).length > 0 ? { credentials: nonEmptyCreds } : {}),
        }
      }
      await api.updateAccount(account.id, payload)
      await onRefresh()
      setEditingId(null)
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "保存账户失败")
    } finally {
      setPendingAction(null)
    }
  }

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
            <div className="mb-4 flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
              <div>
                <h3 className="text-sm font-semibold text-[#14161A]">创建资产账户</h3>
                <p className="mt-0.5 text-xs text-[#767E8F]">
                  选择手工维护，或绑定只读 API 自动同步持仓。
                </p>
              </div>
              <div className="inline-flex rounded-lg border border-[#DCE0E8] bg-white p-0.5">
                <button
                  type="button"
                  onClick={() => {
                    setNewManagementType("manual")
                    setError("")
                    setNotice("")
                  }}
                  className={cn(
                    "rounded-md px-3 py-1.5 text-xs font-medium transition-colors",
                    newManagementType === "manual"
                      ? "bg-[#14161A] text-white"
                      : "text-[#5A6272] hover:text-[#14161A]"
                  )}
                >
                  手工账户
                </button>
                <button
                  type="button"
                  onClick={() => {
                    setNewManagementType("api")
                    setError("")
                    setNotice("")
                  }}
                  className={cn(
                    "flex items-center gap-1 rounded-md px-3 py-1.5 text-xs font-medium transition-colors",
                    newManagementType === "api"
                      ? "bg-indigo-600 text-white"
                      : "text-[#5A6272] hover:text-[#14161A]"
                  )}
                >
                  <Cloud className="h-3.5 w-3.5" />
                  API 托管
                </button>
              </div>
            </div>

            <div className="grid gap-4 sm:grid-cols-2">
              <label className="block">
                <span className={cn(LABEL_CLASS, "mb-1.5")}>账户名称</span>
                <input
                  type="text"
                  value={newName}
                  onChange={(event) => setNewName(event.target.value)}
                  autoFocus
                  placeholder={
                    newManagementType === "api" ? "例如：Binance 现货" : "例如：股票主账户"
                  }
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
                  placeholder={newManagementType === "api" ? "例如：Binance" : "例如：招商证券"}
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

              {newManagementType === "api" && (
                <div className="space-y-4 rounded-xl border border-indigo-200/70 bg-white p-4 sm:col-span-2">
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex items-center gap-2 text-xs font-semibold text-indigo-700">
                      <KeyRound className="h-4 w-4" />
                      外部 API 同步配置
                    </div>
                    <span className="text-[11px] text-[#767E8F]">
                      凭证将使用 AES-256-GCM 加密存储
                    </span>
                  </div>

                  <div className="grid gap-3 sm:grid-cols-2">
                    <label className="block">
                      <span className={cn(LABEL_CLASS, "mb-1.5")}>接入平台</span>
                      <select
                        value={newProvider}
                        onChange={(e) => {
                          setNewProvider(e.target.value)
                          setNewCredentials({})
                        }}
                        className={INPUT_CLASS}
                      >
                        {providers.length > 0 ? (
                          providers.map((p) => (
                            <option key={p.id} value={p.id}>
                              {p.displayName}
                            </option>
                          ))
                        ) : (
                          <option value="binance">Binance（币安）</option>
                        )}
                      </select>
                    </label>

                    {portfolios.length > 0 && (
                      <label className="block">
                        <span className={cn(LABEL_CLASS, "mb-1.5")}>同步目标组合</span>
                        <select
                          value={newTargetPortfolioId}
                          onChange={(e) => setNewTargetPortfolioId(e.target.value)}
                          className={INPUT_CLASS}
                        >
                          {portfolios.map((p) => (
                            <option key={p.id} value={p.id}>
                              {p.name}
                              {p.isDefault ? "（默认）" : ""}
                            </option>
                          ))}
                        </select>
                      </label>
                    )}

                    {(
                      selectedCreateProvider?.credentialFields || [
                        {
                          key: "apiKey",
                          label: "API Key",
                          required: true,
                          secret: false,
                          placeholder: "输入 API Key",
                        },
                        {
                          key: "apiSecret",
                          label: "API Secret",
                          required: true,
                          secret: true,
                          placeholder: "输入 API Secret",
                        },
                      ]
                    ).map((field) => (
                      <label key={field.key} className="block sm:col-span-2">
                        <span className={cn(LABEL_CLASS, "mb-1.5")}>
                          {field.label}
                          {!field.required && (
                            <span className="font-normal text-[#9AA2B1]">（可选）</span>
                          )}
                        </span>
                        <input
                          type={field.secret ? "password" : "text"}
                          value={newCredentials[field.key] || ""}
                          onChange={(e) =>
                            setNewCredentials((prev) => ({
                              ...prev,
                              [field.key]: e.target.value,
                            }))
                          }
                          placeholder={field.placeholder}
                          autoComplete="off"
                          className={cn(INPUT_CLASS, "font-mono text-xs")}
                        />
                      </label>
                    ))}

                    {(selectedCreateProvider?.supportedSyncModes?.length ?? 0) > 1 && (
                      <label className="block">
                        <span className={cn(LABEL_CLASS, "mb-1.5")}>同步模式</span>
                        <select
                          value={newSyncMode}
                          onChange={(e) => setNewSyncMode(e.target.value as AccountSyncMode)}
                          className={INPUT_CLASS}
                        >
                          {selectedCreateProvider?.supportedSyncModes.map((mode) => (
                            <option key={mode} value={mode}>
                              {mode === "transactions" ? "持仓快照 + 交易/分红流水" : "仅持仓快照"}
                            </option>
                          ))}
                        </select>
                      </label>
                    )}

                    <label className="block">
                      <span className={cn(LABEL_CLASS, "mb-1.5")}>
                        自动同步间隔（分钟，0 为关闭）
                      </span>
                      <input
                        type="number"
                        min="0"
                        value={newSyncInterval}
                        onChange={(e) => setNewSyncInterval(e.target.value)}
                        className={INPUT_CLASS}
                      />
                    </label>

                    <label className="flex items-center gap-2 self-end pb-2 text-xs text-[#374151]">
                      <input
                        type="checkbox"
                        checked={newSyncEnabled}
                        onChange={(e) => setNewSyncEnabled(e.target.checked)}
                        className="h-4 w-4 rounded border-[#CBD5E1]"
                      />
                      启用定时自动同步
                    </label>
                  </div>

                  {selectedCreateProvider?.supportsOAuth && (
                    <div className="space-y-2 rounded-lg border border-blue-200/80 bg-blue-50/60 p-3">
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <span className="text-xs font-medium text-blue-900">
                          {selectedCreateProvider.oauthFlow === "scan"
                            ? "扫码授权助手（PKCE，自动轮换 Token）"
                            : "OAuth 2.0 浏览器授权助手（7 天有效）"}
                        </span>
                        <button
                          type="button"
                          onClick={() =>
                            void handleOpenOAuthURL(selectedCreateProvider.id, newCredentials)
                          }
                          disabled={isBusy}
                          className={cn(BTN_SECONDARY, "h-7 px-2.5 text-[11px]")}
                        >
                          {selectedCreateProvider.oauthFlow === "scan"
                            ? "1. 打开扫码授权页"
                            : "1. 打开授权页"}
                        </button>
                      </div>
                      {selectedCreateProvider.oauthFlow === "scan" ? (
                        <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
                          <span className="text-xs text-blue-800/90">
                            {newOAuthSessionId
                              ? "已生成扫码会话，请在手机 App 扫码并确认后点击右侧按钮"
                              : "先点击「1. 打开扫码授权页」在新标签页中扫码确认"}
                          </span>
                          <button
                            type="button"
                            onClick={() => void handleExchangeCreateOAuth()}
                            disabled={isBusy || !newOAuthSessionId}
                            className={cn(BTN_PRIMARY, "h-9 shrink-0 px-3 text-xs")}
                          >
                            {pendingAction === "oauth-exchange-create" ? (
                              <LoaderCircle className="h-3.5 w-3.5 animate-spin" />
                            ) : null}
                            2. 我已扫码确认，获取 Token
                          </button>
                        </div>
                      ) : (
                        <div className="flex flex-col gap-2 sm:flex-row">
                          <input
                            type="text"
                            value={newOAuthCallback}
                            onChange={(e) => setNewOAuthCallback(e.target.value)}
                            placeholder="2. 登录后粘贴浏览器跳转后的完整回调 URL（含 ?code=...）"
                            autoComplete="off"
                            className={cn(INPUT_CLASS, "font-mono text-xs")}
                          />
                          <button
                            type="button"
                            onClick={() => void handleExchangeCreateOAuth()}
                            disabled={isBusy}
                            className={cn(BTN_PRIMARY, "h-9 shrink-0 px-3 text-xs")}
                          >
                            {pendingAction === "oauth-exchange-create" ? (
                              <LoaderCircle className="h-3.5 w-3.5 animate-spin" />
                            ) : null}
                            换取 Token
                          </button>
                        </div>
                      )}
                    </div>
                  )}

                  {selectedCreateProvider?.description && (
                    <p className="text-[11px] text-[#767E8F]">
                      {selectedCreateProvider.description}
                    </p>
                  )}

                  <div className="flex justify-end">
                    <button
                      type="button"
                      onClick={() => void handleTestCreateCredentials()}
                      disabled={isBusy}
                      className={cn(BTN_SECONDARY, "h-8 px-3 text-xs")}
                    >
                      {pendingAction === "test-create" ? (
                        <LoaderCircle className="h-3.5 w-3.5 animate-spin" />
                      ) : (
                        <PlugZap className="h-3.5 w-3.5" />
                      )}
                      测试连接
                    </button>
                  </div>
                </div>
              )}
            </div>

            {notice && (
              <p className="mt-3 flex items-center gap-2 text-xs text-emerald-700">
                <CheckCircle2 className="h-4 w-4 shrink-0" />
                {notice}
              </p>
            )}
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
                const isSaving = pendingAction === account.id
                const isAPI = account.managementType === "api"
                const isSyncing =
                  pendingAction === `sync:${account.id}` || account.syncConfig?.status === "syncing"
                const editProviderMeta = providers.find(
                  (p) => p.id === account.syncConfig?.provider
                )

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
                      <form onSubmit={(event) => void handleUpdate(event, account)} className="p-4">
                        <div className="mb-4 flex items-center justify-between gap-2">
                          <p className="flex items-center gap-2 text-sm font-semibold text-[#14161A]">
                            <Pencil className="h-4 w-4" /> 编辑账户
                          </p>
                          <div className="flex items-center gap-1.5">
                            {isAPI && (
                              <span className="inline-flex items-center gap-1 rounded-full bg-indigo-50 px-2.5 py-1 text-[11px] font-medium text-indigo-700">
                                <Cloud className="h-3 w-3" /> API 托管
                              </span>
                            )}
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

                          {isAPI && (
                            <div className="space-y-3 rounded-xl border border-indigo-200/70 bg-white p-3.5 sm:col-span-2">
                              <div className="flex items-center justify-between text-xs">
                                <span className="font-semibold text-indigo-700">
                                  API 同步设置（
                                  {editProviderMeta?.displayName || account.syncConfig?.provider}）
                                </span>
                                {account.syncConfig?.credentialsHint && (
                                  <span className="font-mono text-[11px] text-[#767E8F]">
                                    当前密钥: {account.syncConfig.credentialsHint}
                                  </span>
                                )}
                              </div>

                              <div className="grid gap-3 sm:grid-cols-2">
                                {portfolios.length > 0 && (
                                  <label className="block">
                                    <span className={cn(LABEL_CLASS, "mb-1")}>目标组合</span>
                                    <select
                                      value={editTargetPortfolioId}
                                      onChange={(e) => setEditTargetPortfolioId(e.target.value)}
                                      className={INPUT_CLASS}
                                    >
                                      {portfolios.map((p) => (
                                        <option key={p.id} value={p.id}>
                                          {p.name}
                                        </option>
                                      ))}
                                    </select>
                                  </label>
                                )}
                                {(editProviderMeta?.supportedSyncModes?.length ?? 0) > 1 && (
                                  <label className="block">
                                    <span className={cn(LABEL_CLASS, "mb-1")}>同步模式</span>
                                    <select
                                      value={editSyncMode}
                                      onChange={(e) =>
                                        setEditSyncMode(e.target.value as AccountSyncMode)
                                      }
                                      className={INPUT_CLASS}
                                    >
                                      {editProviderMeta?.supportedSyncModes.map((mode) => (
                                        <option key={mode} value={mode}>
                                          {mode === "transactions"
                                            ? "持仓快照 + 交易/分红流水"
                                            : "仅持仓快照"}
                                        </option>
                                      ))}
                                    </select>
                                  </label>
                                )}
                                <label className="block">
                                  <span className={cn(LABEL_CLASS, "mb-1")}>
                                    自动同步间隔（分钟）
                                  </span>
                                  <input
                                    type="number"
                                    min="0"
                                    value={editSyncInterval}
                                    onChange={(e) => setEditSyncInterval(e.target.value)}
                                    className={INPUT_CLASS}
                                  />
                                </label>
                                {(
                                  editProviderMeta?.credentialFields || [
                                    {
                                      key: "apiKey",
                                      label: "API Key",
                                      required: false,
                                      secret: false,
                                      placeholder: "留空保持不变",
                                    },
                                    {
                                      key: "apiSecret",
                                      label: "API Secret",
                                      required: false,
                                      secret: true,
                                      placeholder: "留空保持不变",
                                    },
                                  ]
                                ).map((field) => (
                                  <label key={field.key} className="block sm:col-span-2">
                                    <span className={cn(LABEL_CLASS, "mb-1")}>
                                      更新 {field.label}
                                      <span className="font-normal text-[#9AA2B1]">
                                        （留空保持不变）
                                      </span>
                                    </span>
                                    <input
                                      type={field.secret ? "password" : "text"}
                                      value={editCredentials[field.key] || ""}
                                      onChange={(e) =>
                                        setEditCredentials((prev) => ({
                                          ...prev,
                                          [field.key]: e.target.value,
                                        }))
                                      }
                                      placeholder="留空则不修改"
                                      autoComplete="off"
                                      className={cn(INPUT_CLASS, "font-mono text-xs")}
                                    />
                                  </label>
                                ))}
                                <label className="flex items-center gap-2 text-xs text-[#374151] sm:col-span-2">
                                  <input
                                    type="checkbox"
                                    checked={editSyncEnabled}
                                    onChange={(e) => setEditSyncEnabled(e.target.checked)}
                                    className="h-4 w-4 rounded border-[#CBD5E1]"
                                  />
                                  启用定时自动同步
                                </label>
                              </div>

                              {editProviderMeta?.supportsOAuth && (
                                <div className="space-y-2 rounded-lg border border-blue-200/80 bg-blue-50/60 p-3">
                                  <div className="flex flex-wrap items-center justify-between gap-2">
                                    <span className="text-xs font-medium text-blue-900">
                                      {editProviderMeta.oauthFlow === "scan"
                                        ? "重新扫码授权"
                                        : "OAuth 2.0 重新授权（7 天到期续期）"}
                                    </span>
                                    <button
                                      type="button"
                                      onClick={() =>
                                        void handleOpenOAuthURL(
                                          editProviderMeta.id,
                                          editCredentials,
                                          account.id
                                        )
                                      }
                                      disabled={isBusy}
                                      className={cn(BTN_SECONDARY, "h-7 px-2.5 text-[11px]")}
                                    >
                                      {editProviderMeta.oauthFlow === "scan"
                                        ? "1. 打开扫码授权页"
                                        : "1. 打开授权页"}
                                    </button>
                                  </div>
                                  {editProviderMeta.oauthFlow === "scan" ? (
                                    <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
                                      <span className="text-xs text-blue-800/90">
                                        {editOAuthSessionId
                                          ? "已生成扫码会话，手机确认后点击右侧按钮更新授权"
                                          : "先点击「1. 打开扫码授权页」在新标签页中扫码确认"}
                                      </span>
                                      <button
                                        type="button"
                                        onClick={() => void handleExchangeEditOAuth(account)}
                                        disabled={isBusy || !editOAuthSessionId}
                                        className={cn(BTN_PRIMARY, "h-9 shrink-0 px-3 text-xs")}
                                      >
                                        {pendingAction === `oauth-exchange:${account.id}` ? (
                                          <LoaderCircle className="h-3.5 w-3.5 animate-spin" />
                                        ) : null}
                                        2. 我已扫码确认，更新授权
                                      </button>
                                    </div>
                                  ) : (
                                    <div className="flex flex-col gap-2 sm:flex-row">
                                      <input
                                        type="text"
                                        value={editOAuthCallback}
                                        onChange={(e) => setEditOAuthCallback(e.target.value)}
                                        placeholder="2. 粘贴浏览器回调 URL（含 ?code=...）直接更新 Token"
                                        autoComplete="off"
                                        className={cn(INPUT_CLASS, "font-mono text-xs")}
                                      />
                                      <button
                                        type="button"
                                        onClick={() => void handleExchangeEditOAuth(account)}
                                        disabled={isBusy}
                                        className={cn(BTN_PRIMARY, "h-9 shrink-0 px-3 text-xs")}
                                      >
                                        {pendingAction === `oauth-exchange:${account.id}` ? (
                                          <LoaderCircle className="h-3.5 w-3.5 animate-spin" />
                                        ) : null}
                                        更新授权
                                      </button>
                                    </div>
                                  )}
                                </div>
                              )}

                              <div className="flex items-center justify-between border-t border-[#EEF0F4] pt-2.5">
                                <button
                                  type="button"
                                  onClick={() => setConvertTarget(account)}
                                  disabled={isBusy}
                                  className="inline-flex items-center gap-1.5 text-xs font-medium text-amber-700 hover:text-amber-800"
                                >
                                  <Unlink className="h-3.5 w-3.5" />
                                  解除 API 托管并转为手工账户
                                </button>
                              </div>
                            </div>
                          )}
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
                      <div className="flex items-start gap-3 p-4">
                        <div
                          className={cn(
                            "flex h-10 w-10 shrink-0 items-center justify-center rounded-xl",
                            isAPI
                              ? "bg-indigo-50 text-indigo-600"
                              : account.isDefault
                                ? "bg-amber-50 text-amber-700"
                                : "bg-[#F1F3F6] text-[#5A6272]"
                          )}
                        >
                          {isAPI ? (
                            <Cloud className="h-4 w-4" />
                          ) : account.isDefault ? (
                            <Star className="h-4 w-4" />
                          ) : (
                            <Building2 className="h-4 w-4" />
                          )}
                        </div>
                        <div className="min-w-0 flex-1">
                          <div className="flex min-w-0 flex-wrap items-center gap-1.5">
                            <span className="truncate text-sm font-semibold text-[#14161A]">
                              {account.name}
                            </span>
                            {isAPI ? (
                              <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-indigo-50 px-2 py-0.5 text-[10px] font-medium text-indigo-700">
                                API · {account.syncConfig?.provider?.toUpperCase() || "SYNC"}
                              </span>
                            ) : (
                              <span className="inline-flex shrink-0 items-center rounded-full bg-[#F1F3F6] px-2 py-0.5 text-[10px] font-medium text-[#5A6272]">
                                手工
                              </span>
                            )}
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
                              (isAPI
                                ? `最近同步：${formatSyncTime(account.syncConfig?.lastSyncedAt)}${account.syncConfig?.credentialsHint ? ` · 密钥 ${account.syncConfig.credentialsHint}` : ""}`
                                : account.isDefault
                                  ? "默认资产归集账户，不可删除"
                                  : "尚未添加账户描述")}
                          </p>
                          {isAPI && account.syncConfig && (
                            <div className="mt-1.5 flex flex-wrap items-center gap-2 text-[11px]">
                              <span
                                className={cn(
                                  "inline-flex items-center gap-1 rounded-full px-2 py-0.5 font-medium",
                                  account.syncConfig.status === "error"
                                    ? "bg-red-50 text-red-700"
                                    : account.syncConfig.status === "partial"
                                      ? "bg-amber-50 text-amber-700"
                                      : account.syncConfig.status === "success"
                                        ? "bg-emerald-50 text-emerald-700"
                                        : account.syncConfig.status === "syncing"
                                          ? "bg-blue-50 text-blue-700"
                                          : "bg-[#F1F3F6] text-[#5A6272]"
                                )}
                              >
                                {account.syncConfig.status === "error"
                                  ? "同步异常"
                                  : account.syncConfig.status === "partial"
                                    ? "部分成功"
                                    : account.syncConfig.status === "success"
                                      ? "已同步"
                                      : account.syncConfig.status === "syncing"
                                        ? "同步中"
                                        : "待同步"}
                              </span>
                              <span className="text-[#767E8F]">
                                {account.syncConfig.enabled &&
                                account.syncConfig.syncIntervalMinutes > 0
                                  ? `每 ${account.syncConfig.syncIntervalMinutes} 分钟`
                                  : "仅手动同步"}
                              </span>
                              {account.syncConfig.lastError && (
                                <span
                                  className="max-w-xs truncate text-red-600"
                                  title={account.syncConfig.lastError}
                                >
                                  {account.syncConfig.lastError}
                                </span>
                              )}
                            </div>
                          )}
                        </div>
                        <div className="flex shrink-0 items-center gap-1">
                          {isAPI && (
                            <>
                              <button
                                type="button"
                                onClick={() => void handleTestAccount(account)}
                                disabled={isBusy}
                                className={BTN_ICON}
                                title={`测试 ${account.name} 连接`}
                                aria-label={`测试 ${account.name} 连接`}
                              >
                                {pendingAction === `test:${account.id}` ? (
                                  <LoaderCircle className="h-4 w-4 animate-spin" />
                                ) : (
                                  <PlugZap className="h-4 w-4" />
                                )}
                              </button>
                              <button
                                type="button"
                                onClick={() => void handleTriggerSync(account)}
                                disabled={isBusy || isSyncing}
                                className={cn(BTN_ICON, "text-indigo-600 hover:bg-indigo-50")}
                                title={`立即同步 ${account.name}`}
                                aria-label={`立即同步 ${account.name}`}
                              >
                                <RefreshCw className={cn("h-4 w-4", isSyncing && "animate-spin")} />
                              </button>
                            </>
                          )}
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
