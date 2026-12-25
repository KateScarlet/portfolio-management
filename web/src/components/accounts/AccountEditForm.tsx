import { FormEvent, useEffect, useMemo, useState } from "react"
import { AlertCircle, Cloud, Eye, EyeOff, LoaderCircle, Pencil, Save, Star } from "lucide-react"
import * as api from "../../api"
import type { Account, AccountProvider, AccountSyncMode, Holding, Portfolio } from "../../types"
import { cn, formatCurrencyByCode } from "../../utils"
import { BADGE_DIVIDEND, BTN_GHOST, BTN_PRIMARY, INPUT_CLASS, LABEL_CLASS } from "../ui/styles"
import AccountSyncFields from "./AccountSyncFields"

interface AccountEditFormProps {
  account: Account
  providers: AccountProvider[]
  portfolios: Portfolio[]
  pendingAction: string | null
  setPendingAction: (action: string | null) => void
  error: string
  setError: (msg: string) => void
  setNotice: (msg: string) => void
  onRefresh: () => void | Promise<void>
  onSaved: () => void
  onCancel: () => void
  onRequestConvertToManual: (account: Account) => void
}

export default function AccountEditForm({
  account,
  providers,
  portfolios,
  pendingAction,
  setPendingAction,
  error,
  setError,
  setNotice,
  onRefresh,
  onSaved,
  onCancel,
  onRequestConvertToManual,
}: AccountEditFormProps) {
  const [name, setName] = useState(account.name)
  const [desc, setDesc] = useState(account.description || "")
  const [broker, setBroker] = useState(account.broker || "")
  const [targetPortfolioId, setTargetPortfolioId] = useState(
    account.syncConfig?.targetPortfolioId ||
      portfolios.find((p) => p.isDefault)?.id ||
      portfolios[0]?.id ||
      ""
  )
  const initialOptionValues = useMemo(
    () => account.syncConfig?.optionValues ?? {},
    [account.syncConfig?.optionValues]
  )
  const [credentials, setCredentials] = useState<Record<string, string>>(() => ({
    ...initialOptionValues,
  }))
  const [oauthCallback, setOAuthCallback] = useState("")
  const [oauthSessionId, setOAuthSessionId] = useState("")
  const [syncMode, setSyncMode] = useState<AccountSyncMode>(
    account.syncConfig?.syncMode || "snapshot"
  )
  const [syncInterval, setSyncInterval] = useState(
    String(account.syncConfig?.syncIntervalMinutes ?? 60)
  )
  const [syncEnabled, setSyncEnabled] = useState(account.syncConfig?.enabled ?? true)
  const [accountHoldings, setAccountHoldings] = useState<Holding[]>([])
  const [loadedHoldingsAccountId, setLoadedHoldingsAccountId] = useState<string | null>(null)
  const [showVisibleHoldings, setShowVisibleHoldings] = useState(false)
  const [togglingHoldingId, setTogglingHoldingId] = useState<string | null>(null)

  const isBusy = pendingAction !== null
  const isSaving = pendingAction === account.id
  const isAPI = account.managementType === "api"
  const loadingHoldings =
    isAPI &&
    typeof api.fetchAccountHoldings === "function" &&
    loadedHoldingsAccountId !== account.id
  const providerMeta = providers.find((p) => p.id === account.syncConfig?.provider)

  useEffect(() => {
    if (!isAPI || typeof api.fetchAccountHoldings !== "function") return
    let active = true
    api
      .fetchAccountHoldings(account.id, { includeHidden: true })
      .then((list) => {
        if (active && Array.isArray(list)) setAccountHoldings(list)
      })
      .catch(() => {
        // Non-fatal if holdings endpoint is unavailable
      })
      .finally(() => {
        if (active) setLoadedHoldingsAccountId(account.id)
      })
    return () => {
      active = false
    }
  }, [account.id, isAPI])

  const hiddenHoldings = useMemo(
    () => accountHoldings.filter((h) => Boolean(h.hidden)),
    [accountHoldings]
  )
  const visibleHoldings = useMemo(() => accountHoldings.filter((h) => !h.hidden), [accountHoldings])

  const handleToggleHoldingHidden = async (holding: Holding, nextHidden: boolean) => {
    if (!holding.portfolioId || togglingHoldingId) return
    setTogglingHoldingId(holding.id)
    setError("")
    setNotice("")
    try {
      await api.updateHolding(holding.portfolioId, holding.id, { hidden: nextHidden })
      setAccountHoldings((prev) =>
        prev.map((item) => (item.id === holding.id ? { ...item, hidden: nextHidden } : item))
      )
      await onRefresh()
    } catch (caught) {
      setError(
        caught instanceof Error ? caught.message : nextHidden ? "隐藏资产失败" : "恢复显示失败"
      )
    } finally {
      setTogglingHoldingId(null)
    }
  }

  const handleOpenOAuthURL = async () => {
    if (!providerMeta) return
    setPendingAction(`oauth-url:${account.id}`)
    setError("")
    setNotice("")
    try {
      const res = await api.buildProviderOAuthURL({
        provider: providerMeta.id,
        accountId: account.id,
        credentials,
      })
      window.open(res.authUrl, "_blank", "noopener,noreferrer")
      if (res.oauthFlow === "scan" || res.sessionId) {
        setOAuthSessionId(res.sessionId || "")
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

  const handleExchangeOAuth = async () => {
    if (!account.syncConfig?.provider) return
    const isScan = providerMeta?.oauthFlow === "scan"
    const codeOrSession = isScan ? oauthSessionId.trim() : oauthCallback.trim()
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
      for (const [k, v] of Object.entries(credentials)) {
        if (v.trim()) nonEmptyCreds[k] = v.trim()
      }
      const res = await api.exchangeProviderOAuthCode({
        provider: account.syncConfig.provider,
        accountId: account.id,
        credentials: nonEmptyCreds,
        callbackUrl: codeOrSession,
        sessionId: isScan ? codeOrSession : undefined,
      })
      setOAuthCallback("")
      setOAuthSessionId("")
      setNotice(res.message || "OAuth 授权已更新并保存")
      await onRefresh()
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "更新 OAuth 授权失败")
    } finally {
      setPendingAction(null)
    }
  }

  const handleSubmit = async (event: FormEvent) => {
    event.preventDefault()
    const trimmedName = name.trim()
    if (!trimmedName) {
      setError("账户名称不能为空")
      return
    }

    setPendingAction(account.id)
    setError("")
    setNotice("")
    try {
      const payload: Parameters<typeof api.updateAccount>[1] = {
        name: trimmedName,
        broker: broker.trim(),
        description: desc.trim(),
      }
      if (isAPI) {
        const nonEmptyCreds: Record<string, string> = {}
        for (const [k, v] of Object.entries(credentials)) {
          const trimmed = v.trim()
          if (!trimmed) continue
          if (
            Object.prototype.hasOwnProperty.call(initialOptionValues, k) &&
            trimmed === (initialOptionValues[k] || "").trim()
          ) {
            continue
          }
          nonEmptyCreds[k] = trimmed
        }
        payload.syncConfig = {
          targetPortfolioId: targetPortfolioId || undefined,
          syncMode: syncMode || undefined,
          syncIntervalMinutes: Math.max(0, Number.parseInt(syncInterval || "0", 10) || 0),
          enabled: syncEnabled,
          ...(Object.keys(nonEmptyCreds).length > 0 ? { credentials: nonEmptyCreds } : {}),
        }
      }
      await api.updateAccount(account.id, payload)
      await onRefresh()
      onSaved()
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "保存账户失败")
    } finally {
      setPendingAction(null)
    }
  }

  return (
    <form onSubmit={(event) => void handleSubmit(event)} className="p-4">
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
            <span className={cn(BADGE_DIVIDEND, "gap-1 rounded-full px-2.5 py-1 text-[11px]")}>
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
            value={name}
            onChange={(event) => setName(event.target.value)}
            autoFocus
            className={INPUT_CLASS}
          />
        </label>
        <label className="block">
          <span className={cn(LABEL_CLASS, "mb-1.5")}>券商 / 机构</span>
          <input
            type="text"
            value={broker}
            onChange={(event) => setBroker(event.target.value)}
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
            value={desc}
            onChange={(event) => setDesc(event.target.value)}
            placeholder="补充账户用途或备注"
            className={INPUT_CLASS}
          />
        </label>

        {isAPI && (
          <AccountSyncFields
            mode="edit"
            providers={providers}
            selectedProviderMeta={providerMeta}
            providerId={account.syncConfig?.provider || ""}
            credentialsHint={account.syncConfig?.credentialsHint}
            portfolios={portfolios}
            targetPortfolioId={targetPortfolioId}
            credentials={credentials}
            optionValues={initialOptionValues}
            syncMode={syncMode}
            syncInterval={syncInterval}
            syncEnabled={syncEnabled}
            oauthCallback={oauthCallback}
            oauthSessionId={oauthSessionId}
            isBusy={isBusy}
            isExchangingOAuth={pendingAction === `oauth-exchange:${account.id}`}
            onTargetPortfolioChange={setTargetPortfolioId}
            onCredentialChange={(key, value) =>
              setCredentials((prev) => ({ ...prev, [key]: value }))
            }
            onSyncModeChange={setSyncMode}
            onSyncIntervalChange={setSyncInterval}
            onSyncEnabledChange={setSyncEnabled}
            onOAuthCallbackChange={setOAuthCallback}
            onOpenOAuthURL={() => void handleOpenOAuthURL()}
            onExchangeOAuth={() => void handleExchangeOAuth()}
            onRequestConvertToManual={() => onRequestConvertToManual(account)}
          />
        )}

        {isAPI && (loadingHoldings || accountHoldings.length > 0) && (
          <div className="space-y-2.5 rounded-xl border border-[#E6E9EF] bg-white p-3.5 sm:col-span-2">
            <div className="flex items-center justify-between gap-2 text-xs">
              <div className="flex items-center gap-1.5 font-semibold text-[#14161A]">
                <EyeOff className="h-3.5 w-3.5 text-[#5A6272]" />
                <span>资产显示管理</span>
                <span className="font-normal text-[#767E8F]">
                  （已隐藏 {hiddenHoldings.length} / 共 {accountHoldings.length} 项）
                </span>
              </div>
              {visibleHoldings.length > 0 && (
                <button
                  type="button"
                  onClick={() => setShowVisibleHoldings((prev) => !prev)}
                  className="text-[11px] font-medium text-indigo-600 hover:text-indigo-700"
                >
                  {showVisibleHoldings
                    ? "收起正常持仓"
                    : `管理正常持仓 (${visibleHoldings.length})`}
                </button>
              )}
            </div>
            <p className="text-[11px] text-[#767E8F]">
              隐藏的资产仍会随 API 同步更新，但不会计入看板、总资产、收益、快照与通知。
            </p>

            {loadingHoldings ? (
              <div className="flex items-center gap-2 py-2 text-xs text-[#767E8F]">
                <LoaderCircle className="h-3.5 w-3.5 animate-spin" /> 正在加载同步持仓...
              </div>
            ) : (
              <div className="space-y-2">
                {hiddenHoldings.length === 0 && !showVisibleHoldings ? (
                  <p className="text-xs text-[#9AA2B1]">当前没有已隐藏的资产</p>
                ) : (
                  <ul className="max-h-48 divide-y divide-[#EEF0F4] overflow-y-auto rounded-lg border border-[#EEF0F4]">
                    {hiddenHoldings.map((h) => (
                      <li
                        key={h.id}
                        className="flex items-center justify-between gap-2 bg-[#FAFBFD] px-3 py-2 text-xs"
                      >
                        <div className="min-w-0">
                          <span className="font-mono font-medium text-[#374151]">
                            {h.symbol || h.name || "未命名资产"}
                          </span>
                          {h.symbol && h.name && h.name !== h.symbol && (
                            <span className="ml-1.5 text-[11px] text-[#767E8F]">{h.name}</span>
                          )}
                          <span className="ml-2 rounded bg-slate-200/70 px-1.5 py-0.5 text-[10px] text-slate-600">
                            已隐藏
                          </span>
                        </div>
                        <div className="flex shrink-0 items-center gap-2.5">
                          <span className="privacy-sensitive font-mono text-[11px] text-[#767E8F]">
                            {formatCurrencyByCode(h.value, h.currency || "CNY")}
                          </span>
                          <button
                            type="button"
                            disabled={isBusy || togglingHoldingId === h.id}
                            onClick={() => void handleToggleHoldingHidden(h, false)}
                            className="inline-flex items-center gap-1 rounded-md border border-[#DCE0E8] bg-white px-2 py-1 text-[11px] font-medium text-[#14161A] hover:bg-indigo-50 hover:text-indigo-700 disabled:opacity-50"
                          >
                            <Eye className="h-3 w-3" /> 恢复
                          </button>
                        </div>
                      </li>
                    ))}
                    {showVisibleHoldings &&
                      visibleHoldings.map((h) => (
                        <li
                          key={h.id}
                          className="flex items-center justify-between gap-2 bg-white px-3 py-2 text-xs"
                        >
                          <div className="min-w-0">
                            <span className="font-mono font-medium text-[#14161A]">
                              {h.symbol || h.name || "未命名资产"}
                            </span>
                            {h.symbol && h.name && h.name !== h.symbol && (
                              <span className="ml-1.5 text-[11px] text-[#767E8F]">{h.name}</span>
                            )}
                          </div>
                          <div className="flex shrink-0 items-center gap-2.5">
                            <span className="privacy-sensitive font-mono text-[11px] text-[#5A6272]">
                              {formatCurrencyByCode(h.value, h.currency || "CNY")}
                            </span>
                            <button
                              type="button"
                              disabled={isBusy || togglingHoldingId === h.id}
                              onClick={() => void handleToggleHoldingHidden(h, true)}
                              className="inline-flex items-center gap-1 rounded-md border border-[#E6E9EF] bg-[#FAFBFD] px-2 py-1 text-[11px] font-medium text-[#5A6272] hover:bg-slate-100 hover:text-[#14161A] disabled:opacity-50"
                            >
                              <EyeOff className="h-3 w-3" /> 隐藏
                            </button>
                          </div>
                        </li>
                      ))}
                  </ul>
                )}
              </div>
            )}
          </div>
        )}
      </div>

      {error && (
        <p role="alert" className="mt-3 flex items-center gap-2 text-xs text-red-600">
          <AlertCircle className="h-4 w-4 shrink-0" />
          {error}
        </p>
      )}
      <div className="mt-4 flex justify-end gap-2">
        <button type="button" onClick={onCancel} disabled={isBusy} className={BTN_GHOST}>
          取消
        </button>
        <button
          type="submit"
          disabled={isBusy || !name.trim()}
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
  )
}
