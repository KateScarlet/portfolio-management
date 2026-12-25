import { FormEvent, useState } from "react"
import { AlertCircle, CheckCircle2, Cloud, LoaderCircle } from "lucide-react"
import * as api from "../../api"
import type {
  AccountManagementType,
  AccountProvider,
  AccountSyncMode,
  Portfolio,
} from "../../types"
import { cn } from "../../utils"
import { BTN_GHOST, BTN_PRIMARY, INPUT_CLASS, LABEL_CLASS } from "../ui/styles"
import AccountSyncFields from "./AccountSyncFields"

interface AccountCreateFormProps {
  providers: AccountProvider[]
  portfolios: Portfolio[]
  pendingAction: string | null
  setPendingAction: (action: string | null) => void
  error: string
  setError: (msg: string) => void
  notice: string
  setNotice: (msg: string) => void
  onCreated: () => Promise<void>
  onCancel: () => void
}

export default function AccountCreateForm({
  providers,
  portfolios,
  pendingAction,
  setPendingAction,
  error,
  setError,
  notice,
  setNotice,
  onCreated,
  onCancel,
}: AccountCreateFormProps) {
  const [managementType, setManagementType] = useState<AccountManagementType>("manual")
  const [name, setName] = useState("")
  const [desc, setDesc] = useState("")
  const [broker, setBroker] = useState("")
  const [provider, setProvider] = useState(() => providers[0]?.id || "binance")
  const [targetPortfolioId, setTargetPortfolioId] = useState(
    () => portfolios.find((p) => p.isDefault)?.id || portfolios[0]?.id || ""
  )
  const [credentials, setCredentials] = useState<Record<string, string>>({})
  const [oauthCallback, setOAuthCallback] = useState("")
  const [oauthSessionId, setOAuthSessionId] = useState("")
  const [syncMode, setSyncMode] = useState<AccountSyncMode>(
    () => providers[0]?.defaultSyncMode || "transactions"
  )
  const [syncInterval, setSyncInterval] = useState("60")
  const [syncEnabled, setSyncEnabled] = useState(true)

  const isBusy = pendingAction !== null
  const selectedProvider = providers.find((p) => p.id === provider) || providers[0]
  const effectiveProviderId = selectedProvider?.id || provider

  const handleTestCredentials = async () => {
    if (!selectedProvider) return
    setPendingAction("test-create")
    setError("")
    setNotice("")
    try {
      const res = await api.testProviderCredentials({
        provider: selectedProvider.id,
        credentials,
      })
      if (res.credentials) {
        setCredentials(res.credentials)
      }
      setNotice(res.message || "连接测试成功")
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "连接测试失败")
    } finally {
      setPendingAction(null)
    }
  }

  const handleOpenOAuthURL = async () => {
    if (!selectedProvider) return
    setPendingAction("oauth-url-create")
    setError("")
    setNotice("")
    try {
      const res = await api.buildProviderOAuthURL({
        provider: selectedProvider.id,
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
    if (!selectedProvider) return
    const isScan = selectedProvider.oauthFlow === "scan"
    const codeOrSession = isScan ? oauthSessionId.trim() : oauthCallback.trim()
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
        provider: selectedProvider.id,
        credentials,
        callbackUrl: codeOrSession,
        sessionId: isScan ? codeOrSession : undefined,
      })
      if (res.credentials) {
        setCredentials(res.credentials)
      }
      setOAuthCallback("")
      setOAuthSessionId("")
      setNotice(res.message || "OAuth Token 获取成功，已自动填入授权凭证")
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "换取 OAuth Token 失败")
    } finally {
      setPendingAction(null)
    }
  }

  const handleSubmit = async (event: FormEvent) => {
    event.preventDefault()
    const trimmedName = name.trim()
    if (!trimmedName) {
      setError("请输入账户名称")
      return
    }

    setPendingAction("create")
    setError("")
    setNotice("")
    try {
      if (managementType === "api") {
        const interval = Math.max(0, Number.parseInt(syncInterval || "0", 10) || 0)
        await api.createAccount({
          name: trimmedName,
          broker: broker.trim() || selectedProvider?.displayName || undefined,
          description: desc.trim() || undefined,
          managementType: "api",
          syncConfig: {
            provider: effectiveProviderId,
            targetPortfolioId: targetPortfolioId || undefined,
            credentials,
            syncMode: syncMode || selectedProvider?.defaultSyncMode || "transactions",
            syncIntervalMinutes: interval,
            enabled: syncEnabled,
          },
        })
      } else {
        await api.createAccount({
          name: trimmedName,
          broker: broker.trim() || undefined,
          description: desc.trim() || undefined,
        })
      }
      await onCreated()
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "创建账户失败")
    } finally {
      setPendingAction(null)
    }
  }

  return (
    <form
      onSubmit={(e) => void handleSubmit(e)}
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
              setManagementType("manual")
              setError("")
              setNotice("")
            }}
            className={cn(
              "rounded-md px-3 py-1.5 text-xs font-medium transition-colors",
              managementType === "manual"
                ? "bg-[#14161A] text-white"
                : "text-[#5A6272] hover:text-[#14161A]"
            )}
          >
            手工账户
          </button>
          <button
            type="button"
            onClick={() => {
              setManagementType("api")
              setError("")
              setNotice("")
            }}
            className={cn(
              "flex items-center gap-1 rounded-md px-3 py-1.5 text-xs font-medium transition-colors",
              managementType === "api"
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
            value={name}
            onChange={(event) => setName(event.target.value)}
            autoFocus
            placeholder={managementType === "api" ? "例如：Binance 现货" : "例如：股票主账户"}
            className={INPUT_CLASS}
          />
        </label>
        <label className="block">
          <span className={cn(LABEL_CLASS, "mb-1.5")}>
            券商 / 机构 <span className="font-normal text-[#9AA2B1]">（可选）</span>
          </span>
          <input
            type="text"
            value={broker}
            onChange={(event) => setBroker(event.target.value)}
            placeholder={managementType === "api" ? "例如：Binance" : "例如：招商证券"}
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

        {managementType === "api" && (
          <AccountSyncFields
            mode="create"
            providers={providers}
            selectedProviderMeta={selectedProvider}
            providerId={effectiveProviderId}
            portfolios={portfolios}
            targetPortfolioId={targetPortfolioId}
            credentials={credentials}
            syncMode={syncMode}
            syncInterval={syncInterval}
            syncEnabled={syncEnabled}
            oauthCallback={oauthCallback}
            oauthSessionId={oauthSessionId}
            isBusy={isBusy}
            isTestingCredentials={pendingAction === "test-create"}
            isExchangingOAuth={pendingAction === "oauth-exchange-create"}
            onProviderChange={(nextProvider) => {
              setProvider(nextProvider)
              setCredentials({})
              const meta = providers.find((p) => p.id === nextProvider)
              if (meta?.defaultSyncMode) {
                setSyncMode(meta.defaultSyncMode)
              }
            }}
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
            onTestCredentials={() => void handleTestCredentials()}
          />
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
        <button type="button" onClick={onCancel} disabled={isBusy} className={BTN_GHOST}>
          取消
        </button>
        <button
          type="submit"
          disabled={isBusy || !name.trim()}
          className={cn(BTN_PRIMARY, "min-w-24")}
        >
          {pendingAction === "create" && <LoaderCircle className="h-4 w-4 animate-spin" />}
          {pendingAction === "create" ? "创建中" : "创建账户"}
        </button>
      </div>
    </form>
  )
}
