import { Check, KeyRound, LoaderCircle, PlugZap, Unlink } from "lucide-react"
import type { AccountProvider, AccountSyncMode, CredentialFieldSpec, Portfolio } from "../../types"
import { cn } from "../../utils"
import { BTN_SECONDARY, INPUT_CLASS, LABEL_CLASS } from "../ui/styles"
import AccountOAuthSection from "./AccountOAuthSection"
import { DEFAULT_CREATE_CREDENTIAL_FIELDS, DEFAULT_EDIT_CREDENTIAL_FIELDS } from "./utils"

interface AccountSyncFieldsProps {
  mode: "create" | "edit"
  providers: AccountProvider[]
  selectedProviderMeta?: AccountProvider
  providerId: string
  credentialsHint?: string
  portfolios: Portfolio[]
  targetPortfolioId: string
  credentials: Record<string, string>
  optionValues?: Record<string, string>
  syncMode: AccountSyncMode
  syncInterval: string
  syncEnabled: boolean
  oauthCallback: string
  oauthSessionId: string
  isBusy: boolean
  isTestingCredentials?: boolean
  isExchangingOAuth: boolean
  onProviderChange?: (providerId: string) => void
  onTargetPortfolioChange: (portfolioId: string) => void
  onCredentialChange: (key: string, value: string) => void
  onSyncModeChange: (mode: AccountSyncMode) => void
  onSyncIntervalChange: (interval: string) => void
  onSyncEnabledChange: (enabled: boolean) => void
  onOAuthCallbackChange: (value: string) => void
  onOpenOAuthURL: () => void
  onExchangeOAuth: () => void
  onTestCredentials?: () => void
  onRequestConvertToManual?: () => void
}

export default function AccountSyncFields({
  mode,
  providers,
  selectedProviderMeta,
  providerId,
  credentialsHint,
  portfolios,
  targetPortfolioId,
  credentials,
  optionValues,
  syncMode,
  syncInterval,
  syncEnabled,
  oauthCallback,
  oauthSessionId,
  isBusy,
  isTestingCredentials = false,
  isExchangingOAuth,
  onProviderChange,
  onTargetPortfolioChange,
  onCredentialChange,
  onSyncModeChange,
  onSyncIntervalChange,
  onSyncEnabledChange,
  onOAuthCallbackChange,
  onOpenOAuthURL,
  onExchangeOAuth,
  onTestCredentials,
  onRequestConvertToManual,
}: AccountSyncFieldsProps) {
  const isCreate = mode === "create"
  const credentialFields =
    selectedProviderMeta?.credentialFields ||
    (isCreate ? DEFAULT_CREATE_CREDENTIAL_FIELDS : DEFAULT_EDIT_CREDENTIAL_FIELDS)
  const labelSpacing = isCreate ? "mb-1.5" : "mb-1"

  const renderMultiSelectTags = (field: CredentialFieldSpec) => {
    const options = field.options || []
    const hasLoadedOption = !isCreate && Boolean(optionValues?.[field.key]?.trim())
    const raw = (credentials[field.key] || "").trim()
    const hasAllDefault = field.defaultValue === "all"
    const isAllSelected = hasAllDefault && (raw === "all" || (isCreate && raw === ""))
    const selectedSet = new Set(
      raw && raw !== "all"
        ? raw
            .split(",")
            .map((s) => s.trim())
            .filter(Boolean)
        : []
    )

    const handleSelectAll = () => {
      if (isCreate || hasLoadedOption) {
        onCredentialChange(field.key, "all")
      } else {
        onCredentialChange(field.key, isAllSelected ? "" : "all")
      }
    }

    const handleToggleOption = (val: string) => {
      const next = new Set(isAllSelected ? [] : selectedSet)
      if (next.has(val)) {
        next.delete(val)
      } else {
        next.add(val)
      }
      if (next.size === 0) {
        onCredentialChange(field.key, (isCreate || hasLoadedOption) && hasAllDefault ? "all" : "")
        return
      }
      if (hasAllDefault && next.size === options.length) {
        onCredentialChange(field.key, "all")
        return
      }
      const ordered = options.map((o) => o.value).filter((v) => next.has(v))
      onCredentialChange(field.key, ordered.join(","))
    }

    return (
      <div className="flex flex-wrap gap-2">
        {hasAllDefault && (
          <button
            type="button"
            onClick={handleSelectAll}
            aria-pressed={isAllSelected}
            className={cn(
              "inline-flex items-center gap-1 rounded-full border px-3 py-1.5 text-xs font-medium transition-colors",
              isAllSelected
                ? "border-indigo-500 bg-indigo-50 text-indigo-700"
                : "border-[#E2E5EB] bg-white text-[#5A6275] hover:border-[#CBD5E1] hover:bg-[#F8F9FB]"
            )}
          >
            {isAllSelected && <Check className="h-3.5 w-3.5" />}
            全部
          </button>
        )}
        {options.map((opt) => {
          const active = !isAllSelected && selectedSet.has(opt.value)
          return (
            <button
              key={opt.value}
              type="button"
              onClick={() => handleToggleOption(opt.value)}
              aria-pressed={active}
              className={cn(
                "inline-flex items-center gap-1 rounded-full border px-3 py-1.5 text-xs font-medium transition-colors",
                active
                  ? "border-indigo-500 bg-indigo-50 text-indigo-700"
                  : "border-[#E2E5EB] bg-white text-[#5A6275] hover:border-[#CBD5E1] hover:bg-[#F8F9FB]"
              )}
            >
              {active && <Check className="h-3.5 w-3.5" />}
              {opt.label}
            </button>
          )
        })}
      </div>
    )
  }

  return (
    <div
      className={cn(
        "rounded-xl border border-indigo-200/70 bg-white sm:col-span-2",
        isCreate ? "space-y-4 p-4" : "space-y-3 p-3.5"
      )}
    >
      {isCreate ? (
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-2 text-xs font-semibold text-indigo-700">
            <KeyRound className="h-4 w-4" />
            外部 API 同步配置
          </div>
          <span className="text-[11px] text-[#767E8F]">凭证将使用 AES-256-GCM 加密存储</span>
        </div>
      ) : (
        <div className="flex items-center justify-between text-xs">
          <span className="font-semibold text-indigo-700">
            API 同步设置（{selectedProviderMeta?.displayName || providerId}）
          </span>
          {credentialsHint && (
            <span className="font-mono text-[11px] text-[#767E8F]">
              当前密钥: {credentialsHint}
            </span>
          )}
        </div>
      )}

      <div className="grid gap-3 sm:grid-cols-2">
        {isCreate && (
          <label className="block">
            <span className={cn(LABEL_CLASS, labelSpacing)}>接入平台</span>
            <select
              value={providerId}
              onChange={(e) => onProviderChange?.(e.target.value)}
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
        )}

        {portfolios.length > 0 && (
          <label className="block">
            <span className={cn(LABEL_CLASS, labelSpacing)}>
              {isCreate ? "同步目标组合" : "目标组合"}
            </span>
            <select
              value={targetPortfolioId}
              onChange={(e) => onTargetPortfolioChange(e.target.value)}
              className={INPUT_CLASS}
            >
              {portfolios.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                  {isCreate && p.isDefault ? "（默认）" : ""}
                </option>
              ))}
            </select>
          </label>
        )}

        {isCreate ? (
          <>
            {credentialFields.map((field) =>
              field.multiple && field.options && field.options.length > 0 ? (
                <div key={field.key} className="block sm:col-span-2">
                  <span className={cn(LABEL_CLASS, "mb-1.5")}>
                    {field.label}
                    {!field.required && (
                      <span className="font-normal text-[#9AA2B1]">（可选）</span>
                    )}
                  </span>
                  {renderMultiSelectTags(field)}
                </div>
              ) : (
                <label key={field.key} className="block sm:col-span-2">
                  <span className={cn(LABEL_CLASS, "mb-1.5")}>
                    {field.label}
                    {!field.required && (
                      <span className="font-normal text-[#9AA2B1]">（可选）</span>
                    )}
                  </span>
                  <input
                    type={field.secret ? "password" : "text"}
                    value={credentials[field.key] || ""}
                    onChange={(e) => onCredentialChange(field.key, e.target.value)}
                    placeholder={field.placeholder}
                    autoComplete="off"
                    className={cn(INPUT_CLASS, "font-mono text-xs")}
                  />
                </label>
              )
            )}

            {(selectedProviderMeta?.supportedSyncModes?.length ?? 0) > 1 && (
              <label className="block">
                <span className={cn(LABEL_CLASS, "mb-1.5")}>同步模式</span>
                <select
                  value={syncMode}
                  onChange={(e) => onSyncModeChange(e.target.value as AccountSyncMode)}
                  className={INPUT_CLASS}
                >
                  {selectedProviderMeta?.supportedSyncModes.map((m) => (
                    <option key={m} value={m}>
                      {m === "transactions" ? "持仓快照 + 交易/分红流水" : "仅持仓快照"}
                    </option>
                  ))}
                </select>
              </label>
            )}

            <label className="block">
              <span className={cn(LABEL_CLASS, "mb-1.5")}>自动同步间隔（分钟，0 为关闭）</span>
              <input
                type="number"
                min="0"
                value={syncInterval}
                onChange={(e) => onSyncIntervalChange(e.target.value)}
                className={INPUT_CLASS}
              />
            </label>

            <label className="flex items-center gap-2 self-end pb-2 text-xs text-[#374151]">
              <input
                type="checkbox"
                checked={syncEnabled}
                onChange={(e) => onSyncEnabledChange(e.target.checked)}
                className="h-4 w-4 rounded border-[#CBD5E1]"
              />
              启用定时自动同步
            </label>
          </>
        ) : (
          <>
            {(selectedProviderMeta?.supportedSyncModes?.length ?? 0) > 1 && (
              <label className="block">
                <span className={cn(LABEL_CLASS, "mb-1")}>同步模式</span>
                <select
                  value={syncMode}
                  onChange={(e) => onSyncModeChange(e.target.value as AccountSyncMode)}
                  className={INPUT_CLASS}
                >
                  {selectedProviderMeta?.supportedSyncModes.map((m) => (
                    <option key={m} value={m}>
                      {m === "transactions" ? "持仓快照 + 交易/分红流水" : "仅持仓快照"}
                    </option>
                  ))}
                </select>
              </label>
            )}

            <label className="block">
              <span className={cn(LABEL_CLASS, "mb-1")}>自动同步间隔（分钟）</span>
              <input
                type="number"
                min="0"
                value={syncInterval}
                onChange={(e) => onSyncIntervalChange(e.target.value)}
                className={INPUT_CLASS}
              />
            </label>

            {credentialFields.map((field) =>
              field.multiple && field.options && field.options.length > 0 ? (
                <div key={field.key} className="block sm:col-span-2">
                  <span className={cn(LABEL_CLASS, "mb-1.5")}>
                    {optionValues?.[field.key]?.trim() ? field.label : `更新 ${field.label}`}
                    <span className="font-normal text-[#9AA2B1]">
                      {optionValues?.[field.key]?.trim()
                        ? "（已显示当前范围）"
                        : "（未选保持不变）"}
                    </span>
                  </span>
                  {renderMultiSelectTags(field)}
                </div>
              ) : (
                <label key={field.key} className="block sm:col-span-2">
                  <span className={cn(LABEL_CLASS, "mb-1")}>
                    更新 {field.label}
                    <span className="font-normal text-[#9AA2B1]">（留空保持不变）</span>
                  </span>
                  <input
                    type={field.secret ? "password" : "text"}
                    value={credentials[field.key] || ""}
                    onChange={(e) => onCredentialChange(field.key, e.target.value)}
                    placeholder="留空则不修改"
                    autoComplete="off"
                    className={cn(INPUT_CLASS, "font-mono text-xs")}
                  />
                </label>
              )
            )}

            <label className="flex items-center gap-2 text-xs text-[#374151] sm:col-span-2">
              <input
                type="checkbox"
                checked={syncEnabled}
                onChange={(e) => onSyncEnabledChange(e.target.checked)}
                className="h-4 w-4 rounded border-[#CBD5E1]"
              />
              启用定时自动同步
            </label>
          </>
        )}
      </div>

      {selectedProviderMeta?.supportsOAuth && (
        <AccountOAuthSection
          mode={mode}
          provider={selectedProviderMeta}
          oauthCallback={oauthCallback}
          oauthSessionId={oauthSessionId}
          isBusy={isBusy}
          isExchanging={isExchangingOAuth}
          onOAuthCallbackChange={onOAuthCallbackChange}
          onOpenOAuthURL={onOpenOAuthURL}
          onExchangeOAuth={onExchangeOAuth}
        />
      )}

      {isCreate ? (
        <>
          {selectedProviderMeta?.description && (
            <p className="text-[11px] text-[#767E8F]">{selectedProviderMeta.description}</p>
          )}
          <div className="flex justify-end">
            <button
              type="button"
              onClick={onTestCredentials}
              disabled={isBusy}
              className={cn(BTN_SECONDARY, "h-8 px-3 text-xs")}
            >
              {isTestingCredentials ? (
                <LoaderCircle className="h-3.5 w-3.5 animate-spin" />
              ) : (
                <PlugZap className="h-3.5 w-3.5" />
              )}
              测试连接
            </button>
          </div>
        </>
      ) : (
        <div className="flex items-center justify-between border-t border-[#EEF0F4] pt-2.5">
          <button
            type="button"
            onClick={onRequestConvertToManual}
            disabled={isBusy}
            className="inline-flex items-center gap-1.5 text-xs font-medium text-amber-700 hover:text-amber-800"
          >
            <Unlink className="h-3.5 w-3.5" />
            解除 API 托管并转为手工账户
          </button>
        </div>
      )}
    </div>
  )
}
