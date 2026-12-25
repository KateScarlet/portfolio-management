import { LoaderCircle } from "lucide-react"
import type { AccountProvider } from "../../types"
import { cn } from "../../utils"
import { BTN_PRIMARY, BTN_SECONDARY, INPUT_CLASS } from "../ui/styles"

interface AccountOAuthSectionProps {
  mode: "create" | "edit"
  provider: AccountProvider
  oauthCallback: string
  oauthSessionId: string
  isBusy: boolean
  isExchanging: boolean
  onOAuthCallbackChange: (value: string) => void
  onOpenOAuthURL: () => void
  onExchangeOAuth: () => void
}

export default function AccountOAuthSection({
  mode,
  provider,
  oauthCallback,
  oauthSessionId,
  isBusy,
  isExchanging,
  onOAuthCallbackChange,
  onOpenOAuthURL,
  onExchangeOAuth,
}: AccountOAuthSectionProps) {
  const isCreate = mode === "create"
  const isScan = provider.oauthFlow === "scan"

  const title = isCreate
    ? isScan
      ? "扫码授权助手（PKCE，自动轮换 Token）"
      : "OAuth 2.0 浏览器授权助手（7 天有效）"
    : isScan
      ? "重新扫码授权"
      : "OAuth 2.0 重新授权（7 天到期续期）"

  const scanHint = oauthSessionId
    ? isCreate
      ? "已生成扫码会话，请在手机 App 扫码并确认后点击右侧按钮"
      : "已生成扫码会话，手机确认后点击右侧按钮更新授权"
    : "先点击「1. 打开扫码授权页」在新标签页中扫码确认"

  const scanActionLabel = isCreate ? "2. 我已扫码确认，获取 Token" : "2. 我已扫码确认，更新授权"
  const callbackPlaceholder = isCreate
    ? "2. 登录后粘贴浏览器跳转后的完整回调 URL（含 ?code=...）"
    : "2. 粘贴浏览器回调 URL（含 ?code=...）直接更新 Token"
  const callbackActionLabel = isCreate ? "换取 Token" : "更新授权"

  return (
    <div className="space-y-2 rounded-lg border border-blue-200/80 bg-blue-50/60 p-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="text-xs font-medium text-blue-900">{title}</span>
        <button
          type="button"
          onClick={onOpenOAuthURL}
          disabled={isBusy}
          className={cn(BTN_SECONDARY, "h-7 px-2.5 text-[11px]")}
        >
          {isScan ? "1. 打开扫码授权页" : "1. 打开授权页"}
        </button>
      </div>
      {isScan ? (
        <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
          <span className="text-xs text-blue-800/90">{scanHint}</span>
          <button
            type="button"
            onClick={onExchangeOAuth}
            disabled={isBusy || !oauthSessionId}
            className={cn(BTN_PRIMARY, "h-9 shrink-0 px-3 text-xs")}
          >
            {isExchanging ? <LoaderCircle className="h-3.5 w-3.5 animate-spin" /> : null}
            {scanActionLabel}
          </button>
        </div>
      ) : (
        <div className="flex flex-col gap-2 sm:flex-row">
          <input
            type="text"
            value={oauthCallback}
            onChange={(e) => onOAuthCallbackChange(e.target.value)}
            placeholder={callbackPlaceholder}
            autoComplete="off"
            className={cn(INPUT_CLASS, "font-mono text-xs")}
          />
          <button
            type="button"
            onClick={onExchangeOAuth}
            disabled={isBusy}
            className={cn(BTN_PRIMARY, "h-9 shrink-0 px-3 text-xs")}
          >
            {isExchanging ? <LoaderCircle className="h-3.5 w-3.5 animate-spin" /> : null}
            {callbackActionLabel}
          </button>
        </div>
      )}
    </div>
  )
}
