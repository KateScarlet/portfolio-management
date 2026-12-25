import { ChartPie, Eye, EyeOff, LayoutGrid, LoaderCircle, LogOut, RefreshCw } from "lucide-react"
import type { Account, Portfolio, Settings, SyncStatus, UserInfo } from "../types"
import AccountSelector from "./AccountSelector"
import PortfolioSelector from "./PortfolioSelector"
import SettingsPanel from "./SettingsPanel"
import UserManager from "./UserManager"
import { BTN_ICON } from "./ui/styles"

interface AppHeaderProps {
  user: UserInfo
  viewMode: "portfolio" | "account"
  onChangeViewMode: (mode: "portfolio" | "account") => void
  portfolios: Portfolio[]
  currentPortfolio: Portfolio
  onSelectPortfolio: (portfolio: Portfolio) => void
  onManagePortfolios: () => void
  accounts: Account[]
  currentAccount: Account | null
  onSelectAccount: (account: Account | null) => void
  onManageAccounts: () => void
  syncStatus: SyncStatus | null
  onTriggerSync: () => void
  privacyMode: boolean
  onTogglePrivacyMode: () => void
  onShowSummary: () => void
  editingLayout: boolean
  onToggleEditingLayout: () => void
  settings: Settings
  onSaveSettings: (next: Settings) => Promise<void>
  onDataChanged: () => Promise<void>
  onLogout: () => void
}

export default function AppHeader({
  user,
  viewMode,
  onChangeViewMode,
  portfolios,
  currentPortfolio,
  onSelectPortfolio,
  onManagePortfolios,
  accounts,
  currentAccount,
  onSelectAccount,
  onManageAccounts,
  syncStatus,
  onTriggerSync,
  privacyMode,
  onTogglePrivacyMode,
  onShowSummary,
  editingLayout,
  onToggleEditingLayout,
  settings,
  onSaveSettings,
  onDataChanged,
  onLogout,
}: AppHeaderProps) {
  return (
    <header className="sticky top-0 z-20 shrink-0 border-b border-[#E6E9EF] bg-white/85 backdrop-blur-md">
      <div className="mx-auto flex w-full max-w-[1400px] flex-col gap-2.5 px-3 py-2.5 sm:px-8 lg:min-h-16 lg:flex-row lg:items-center lg:justify-between lg:gap-3">
        <div className="flex items-center justify-between gap-2 lg:contents">
          <div className="flex min-w-0 items-center gap-2.5 lg:order-1">
            <img src="/logo.svg" alt="投资组合管理" className="h-7 w-7 shrink-0" />
            <h1 className="whitespace-nowrap text-[15px] font-semibold tracking-tight text-[#14161A] sm:text-base">
              投资组合管理
            </h1>
          </div>

          <div className="flex shrink-0 items-center gap-1 sm:gap-2 lg:order-3">
            {syncStatus &&
              (syncStatus.syncing || syncStatus.lastSyncAt || syncStatus.lastSyncErr) && (
                <button
                  type="button"
                  onClick={onTriggerSync}
                  disabled={syncStatus.syncing}
                  className={`inline-flex h-9 w-9 items-center justify-center rounded-lg border p-0 text-[11px] font-medium transition-colors disabled:opacity-50 md:h-auto md:w-auto md:gap-1.5 md:px-2.5 md:py-1 ${
                    syncStatus.lastSyncErr
                      ? "border-red-200 bg-red-50 text-red-700 hover:bg-red-100"
                      : "border-[#E6E9EF] bg-[#FAFBFD] text-[#5A6272] hover:border-[#CFD5DF] hover:text-[#14161A]"
                  }`}
                  title={
                    syncStatus.lastSyncErr ? `同步失败: ${syncStatus.lastSyncErr}` : "手动同步价格"
                  }
                  aria-label={
                    syncStatus.lastSyncErr ? `同步失败: ${syncStatus.lastSyncErr}` : "手动同步价格"
                  }
                >
                  {syncStatus.syncing ? (
                    <LoaderCircle className="h-3.5 w-3.5 animate-spin md:h-3 md:w-3" />
                  ) : (
                    <RefreshCw className="h-3.5 w-3.5 md:h-3 md:w-3" />
                  )}
                  <span className="hidden max-w-44 truncate md:inline">
                    {syncStatus.syncing
                      ? "同步中..."
                      : syncStatus.lastSyncErr
                        ? `同步失败: ${syncStatus.lastSyncErr}`
                        : `已同步 ${new Date(syncStatus.lastSyncAt).toLocaleTimeString()}`}
                  </span>
                </button>
              )}
            <button
              type="button"
              onClick={onTogglePrivacyMode}
              aria-pressed={privacyMode}
              className={`${BTN_ICON} ${privacyMode ? "bg-[#EFF1F5] text-[#14161A]" : ""}`}
              title={privacyMode ? "显示金额 (Alt+P)" : "隐私模式：隐藏金额 (Alt+P)"}
              aria-label={privacyMode ? "显示金额" : "隐藏金额"}
            >
              {privacyMode ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
            </button>
            <button
              type="button"
              onClick={onShowSummary}
              className={BTN_ICON}
              title="查看投资组合汇总"
              aria-label="查看投资组合汇总"
            >
              <ChartPie className="h-4 w-4" />
            </button>
            {viewMode === "portfolio" && (
              <button
                type="button"
                onClick={onToggleEditingLayout}
                aria-pressed={editingLayout}
                className={`${BTN_ICON} ${editingLayout ? "bg-indigo-50 text-indigo-700 ring-1 ring-indigo-200" : ""}`}
                title={editingLayout ? "完成卡片布局调整" : "自定义卡片位置与宽度"}
                aria-label={editingLayout ? "完成卡片布局调整" : "自定义卡片位置与宽度"}
              >
                <LayoutGrid className="h-4 w-4" />
              </button>
            )}
            <SettingsPanel
              settings={settings}
              onSave={onSaveSettings}
              userRole={user.role}
              portfolioId={currentPortfolio.id}
              onDataChanged={onDataChanged}
            />
            {user.role === "admin" && <UserManager currentUser={user} />}
            <span className="mx-1 hidden h-5 w-px bg-[#E6E9EF] sm:block" aria-hidden="true" />
            <div className="flex items-center gap-2">
              <span className="hidden rounded-lg bg-[#F1F3F6] px-2 py-1 text-xs font-medium text-[#4B5262] sm:inline">
                {user.username}
              </span>
              <button
                type="button"
                onClick={onLogout}
                className="inline-flex h-9 items-center gap-1 rounded-lg px-2 text-xs font-medium text-[#5A6272] transition-colors hover:bg-[#F1F3F6] hover:text-[#14161A] sm:h-8"
                title="退出登录"
                aria-label="退出登录"
              >
                <LogOut className="h-3.5 w-3.5" />
                <span className="hidden sm:inline">退出</span>
              </button>
            </div>
          </div>
        </div>

        <div className="flex w-full items-center gap-2 lg:order-2 lg:w-auto lg:flex-1 lg:pl-2">
          <div
            role="tablist"
            aria-label="资产视图"
            className="relative grid shrink-0 grid-cols-2 items-center rounded-xl bg-[#EFF1F5] p-0.5"
          >
            <span
              aria-hidden="true"
              className={`absolute inset-y-0.5 left-0.5 w-[calc(50%-2px)] rounded-[10px] bg-white shadow-xs transition-transform duration-300 ease-out motion-reduce:transition-none ${
                viewMode === "account" ? "translate-x-full" : "translate-x-0"
              }`}
            />
            <button
              type="button"
              role="tab"
              aria-selected={viewMode === "portfolio"}
              aria-controls="view-panel"
              onClick={() => onChangeViewMode("portfolio")}
              className={`relative z-1 whitespace-nowrap rounded-[10px] px-2.5 py-1.5 text-xs font-medium transition-colors duration-200 sm:px-3 sm:py-1 ${
                viewMode === "portfolio" ? "text-[#14161A]" : "text-[#5A6272] hover:text-[#14161A]"
              }`}
            >
              组合视图
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={viewMode === "account"}
              aria-controls="view-panel"
              onClick={() => onChangeViewMode("account")}
              className={`relative z-1 whitespace-nowrap rounded-[10px] px-2.5 py-1.5 text-xs font-medium transition-colors duration-200 sm:px-3 sm:py-1 ${
                viewMode === "account" ? "text-[#14161A]" : "text-[#5A6272] hover:text-[#14161A]"
              }`}
            >
              账户视图
            </button>
          </div>
          <span className="hidden h-5 w-px bg-[#E6E9EF] lg:block" aria-hidden="true" />
          {viewMode === "portfolio" && (
            <PortfolioSelector
              portfolios={portfolios}
              current={currentPortfolio}
              onSelect={onSelectPortfolio}
              onManage={onManagePortfolios}
              className="flex-1 lg:flex-none"
            />
          )}
          {viewMode === "account" && (
            <AccountSelector
              accounts={accounts}
              current={currentAccount}
              onSelect={onSelectAccount}
              onManage={onManageAccounts}
              className="flex-1 lg:flex-none"
            />
          )}
        </div>
      </div>
    </header>
  )
}
