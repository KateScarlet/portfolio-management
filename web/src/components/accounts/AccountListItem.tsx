import {
  Building2,
  Check,
  Cloud,
  LoaderCircle,
  Pencil,
  PlugZap,
  RefreshCw,
  Star,
  Trash2,
} from "lucide-react"
import type { Account } from "../../types"
import { cn } from "../../utils"
import { BADGE_DIVIDEND, BADGE_NEUTRAL, BTN_ICON } from "../ui/styles"
import { formatSyncTime } from "./utils"

interface AccountListItemProps {
  account: Account
  isBusy: boolean
  isTesting: boolean
  isSyncing: boolean
  onTest: (account: Account) => void
  onSync: (account: Account) => void
  onEdit: (account: Account) => void
  onDelete: (account: Account) => void
}

export default function AccountListItem({
  account,
  isBusy,
  isTesting,
  isSyncing,
  onTest,
  onSync,
  onEdit,
  onDelete,
}: AccountListItemProps) {
  const isAPI = account.managementType === "api"

  return (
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
          <span className="truncate text-sm font-semibold text-[#14161A]">{account.name}</span>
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
            <span className={cn(BADGE_DIVIDEND, "shrink-0 gap-1 rounded-full px-2")}>
              <Check className="h-3 w-3" /> 默认
            </span>
          )}
          {account.broker && (
            <span className={cn(BADGE_NEUTRAL, "max-w-28 shrink rounded-full px-2 text-[10px]")}>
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
              {account.syncConfig.enabled && account.syncConfig.syncIntervalMinutes > 0
                ? `每 ${account.syncConfig.syncIntervalMinutes} 分钟`
                : "仅手动同步"}
            </span>
            {account.syncConfig.lastError && (
              <span className="max-w-xs truncate text-red-600" title={account.syncConfig.lastError}>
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
              onClick={() => onTest(account)}
              disabled={isBusy}
              className={BTN_ICON}
              title={`测试 ${account.name} 连接`}
              aria-label={`测试 ${account.name} 连接`}
            >
              {isTesting ? (
                <LoaderCircle className="h-4 w-4 animate-spin" />
              ) : (
                <PlugZap className="h-4 w-4" />
              )}
            </button>
            <button
              type="button"
              onClick={() => onSync(account)}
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
          onClick={() => onEdit(account)}
          disabled={isBusy}
          className={BTN_ICON}
          title={`编辑 ${account.name}`}
          aria-label={`编辑 ${account.name}`}
        >
          <Pencil className="h-4 w-4" />
        </button>
        <button
          type="button"
          onClick={() => onDelete(account)}
          disabled={account.isDefault || isBusy}
          className={cn(
            BTN_ICON,
            "text-[#9AA2B1] hover:bg-red-50 hover:text-red-600 disabled:hover:bg-transparent disabled:hover:text-[#9AA2B1]"
          )}
          title={account.isDefault ? "默认账户不能删除" : `删除 ${account.name}`}
          aria-label={account.isDefault ? "默认账户不能删除" : `删除 ${account.name}`}
        >
          <Trash2 className="h-4 w-4" />
        </button>
      </div>
    </div>
  )
}
