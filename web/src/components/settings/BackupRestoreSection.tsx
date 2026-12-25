import { useRef, useState } from "react"
import { format } from "date-fns"
import { AlertCircle, Database, Download, LoaderCircle, Upload } from "lucide-react"
import { RestoreMode, RestoreResult } from "../../types"
import * as api from "../../api"
import { cn } from "../../utils"
import ConfirmDialog from "../ConfirmDialog"
import { useToast } from "../toast-context"
import { BADGE_NEUTRAL, BTN_DANGER, BTN_PRIMARY, BTN_SECONDARY } from "../ui/styles"

interface BackupRestoreSectionProps {
  onRestored?: () => void | Promise<void>
}

export default function BackupRestoreSection({ onRestored }: BackupRestoreSectionProps) {
  const { showToast } = useToast()
  const fileInputRef = useRef<HTMLInputElement>(null)
  const [includeSecrets, setIncludeSecrets] = useState(false)
  const [downloading, setDownloading] = useState(false)
  const [mode, setMode] = useState<RestoreMode>("merge")
  const [parsedBackup, setParsedBackup] = useState<unknown>(null)
  const [fileName, setFileName] = useState("")
  const [preview, setPreview] = useState<RestoreResult | null>(null)
  const [previewError, setPreviewError] = useState("")
  const [previewing, setPreviewing] = useState(false)
  const [restoring, setRestoring] = useState(false)
  const [confirmReplaceOpen, setConfirmReplaceOpen] = useState(false)

  const handleDownloadBackup = async () => {
    setDownloading(true)
    try {
      await api.downloadBackup(includeSecrets)
      showToast("完整备份已下载", "success")
    } catch (e) {
      showToast(e instanceof Error ? e.message : "下载备份失败", "error")
    } finally {
      setDownloading(false)
    }
  }

  const runPreview = async (backupObj: unknown, nextMode: RestoreMode) => {
    setPreviewing(true)
    setPreviewError("")
    try {
      const res = await api.restoreBackup({
        mode: nextMode,
        dryRun: true,
        backup: backupObj,
      })
      setPreview(res)
    } catch (e) {
      setPreview(null)
      setPreviewError(e instanceof Error ? e.message : "备份校验失败")
    } finally {
      setPreviewing(false)
    }
  }

  const handleFileChange = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    e.target.value = ""
    if (!file) return
    try {
      const text = await file.text()
      const parsed = JSON.parse(text) as unknown
      setParsedBackup(parsed)
      setFileName(file.name)
      await runPreview(parsed, mode)
    } catch (err) {
      setParsedBackup(null)
      setPreview(null)
      setPreviewError(err instanceof Error ? `JSON 解析失败：${err.message}` : "JSON 解析失败")
    }
  }

  const handleModeChange = async (nextMode: RestoreMode) => {
    setMode(nextMode)
    if (parsedBackup) {
      await runPreview(parsedBackup, nextMode)
    }
  }

  const executeRestore = async () => {
    if (!parsedBackup || !preview) return
    setRestoring(true)
    setConfirmReplaceOpen(false)
    try {
      const res = await api.restoreBackup({
        mode,
        dryRun: false,
        backup: parsedBackup,
      })
      showToast(
        mode === "replace"
          ? `覆盖恢复完成：已还原 ${res.counts.portfolios} 个组合、${res.counts.holdings} 项持仓`
          : `合并导入完成：已追加 ${res.counts.portfolios} 个组合、${res.counts.holdings} 项持仓`,
        "success"
      )
      setParsedBackup(null)
      setFileName("")
      setPreview(null)
      setPreviewError("")
      await onRestored?.()
    } catch (e) {
      showToast(e instanceof Error ? e.message : "恢复备份失败", "error")
    } finally {
      setRestoring(false)
    }
  }

  const countEntries = preview
    ? [
        { label: "组合", value: preview.counts.portfolios },
        { label: "账户", value: preview.counts.accounts },
        { label: "持仓", value: preview.counts.holdings },
        { label: "交易批次", value: preview.counts.holdingLots },
        { label: "分红记录", value: preview.counts.dividends },
        { label: "可用资金", value: preview.counts.availableFunds },
        { label: "资金流水", value: preview.counts.fundTransactions },
        { label: "历史快照", value: preview.counts.records },
        { label: "设置项", value: preview.counts.settings },
        ...(preview.counts.tags !== undefined
          ? [{ label: "自定义标签", value: preview.counts.tags }]
          : []),
        ...(preview.counts.holdingTags !== undefined
          ? [{ label: "持仓标签", value: preview.counts.holdingTags }]
          : []),
        ...(preview.counts.portfolioTagTargets !== undefined
          ? [{ label: "标签目标占比", value: preview.counts.portfolioTagTargets }]
          : []),
      ]
    : []

  const formatExportedAt = (iso?: string) => {
    if (!iso) return "-"
    const d = new Date(iso)
    return Number.isNaN(d.getTime()) ? "-" : format(d, "yyyy-MM-dd HH:mm")
  }

  return (
    <div className="space-y-4">
      {/* Backup Export Card */}
      <div className="space-y-3 rounded-xl border border-[#EEF0F4] bg-[#FAFBFD]/60 p-4">
        <div className="flex items-center gap-2 text-sm font-semibold text-[#14161A]">
          <Database className="h-4 w-4 text-[#5A6272]" />
          <span>完整数据备份</span>
        </div>
        <p className="text-xs text-[#767E8F]">
          导出当前用户的全部组合、账户、持仓、批次、分红、资金流水、历史快照、自定义标签（含目标占比）及设置（不含密码与
          Passkey 凭据）。
        </p>

        <label className="flex items-center gap-2 text-xs text-[#4B5262]">
          <input
            type="checkbox"
            checked={includeSecrets}
            onChange={(e) => setIncludeSecrets(e.target.checked)}
            className="h-4 w-4 rounded border-[#DCE0E8] accent-[#14161A]"
          />
          <span>包含通知密钥（Telegram Bot Token / Bark Device Key）</span>
        </label>

        <div>
          <button
            type="button"
            disabled={downloading}
            onClick={() => void handleDownloadBackup()}
            className={cn(BTN_PRIMARY, "h-9 px-3.5 text-xs sm:h-8")}
          >
            {downloading ? (
              <LoaderCircle className="h-3.5 w-3.5 animate-spin" />
            ) : (
              <Download className="h-3.5 w-3.5" />
            )}
            下载完整备份 (.json)
          </button>
        </div>
      </div>

      {/* Restore Card */}
      <div className="space-y-3 rounded-xl border border-[#EEF0F4] bg-[#FAFBFD]/60 p-4">
        <div>
          <p className="text-sm font-semibold text-[#14161A]">从备份恢复</p>
          <p className="mt-1 text-xs text-[#767E8F]">
            上传前会先执行完整性校验与预览；恢复过程在单个数据库事务内完成，所有 ID 将重新映射。
          </p>
        </div>

        <div className="flex flex-wrap gap-2">
          <button
            type="button"
            onClick={() => void handleModeChange("merge")}
            aria-pressed={mode === "merge"}
            className={cn(
              "rounded-full border px-3 py-1.5 text-xs font-medium transition-all",
              mode === "merge"
                ? "border-[#14161A] bg-[#14161A] text-white"
                : "border-[#DCE0E8] bg-white text-[#5A6272] hover:border-[#BFC6D2]"
            )}
          >
            合并导入
          </button>
          <button
            type="button"
            onClick={() => void handleModeChange("replace")}
            aria-pressed={mode === "replace"}
            className={cn(
              "rounded-full border px-3 py-1.5 text-xs font-medium transition-all",
              mode === "replace"
                ? "border-red-600 bg-red-600 text-white"
                : "border-[#DCE0E8] bg-white text-[#5A6272] hover:border-red-300 hover:text-red-700"
            )}
          >
            覆盖恢复
          </button>
        </div>

        <p
          className={cn(
            "text-xs",
            mode === "replace" ? "font-medium text-red-700" : "text-[#767E8F]"
          )}
        >
          {mode === "replace"
            ? "注意：覆盖恢复将清空当前用户的全部组合、账户、持仓、资金流水、快照与设置后还原。"
            : "合并导入会保留现有数据，追加备份中的组合与账户；同名组合或账户会自动添加“（导入）”后缀。"}
        </p>

        <div className="flex flex-wrap items-center gap-2">
          <input
            ref={fileInputRef}
            type="file"
            accept=".json,application/json"
            aria-label="选择备份 JSON 文件"
            onChange={(e) => void handleFileChange(e)}
            className="hidden"
          />
          <button
            type="button"
            disabled={previewing || restoring}
            onClick={() => fileInputRef.current?.click()}
            className={cn(BTN_SECONDARY, "h-9 px-3 text-xs sm:h-8")}
          >
            {previewing ? (
              <LoaderCircle className="h-3.5 w-3.5 animate-spin" />
            ) : (
              <Upload className="h-3.5 w-3.5" />
            )}
            选择备份文件
          </button>
          {fileName && <span className="truncate text-xs text-[#5A6272]">{fileName}</span>}
        </div>

        {previewError && (
          <div
            role="alert"
            className="flex items-start gap-2 rounded-lg border border-red-200/70 bg-red-50 px-3 py-2 text-xs text-red-700"
          >
            <AlertCircle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
            <span>{previewError}</span>
          </div>
        )}

        {preview && (
          <div className="space-y-3 rounded-xl border border-[#E6E9EF] bg-white p-3 text-xs">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="font-semibold text-[#14161A]">备份预览</span>
              <div className="flex flex-wrap items-center gap-1.5">
                <span className={BADGE_NEUTRAL}>v{preview.metadata.formatVersion}</span>
                <span className="font-mono text-[11px] text-[#767E8F]">
                  {formatExportedAt(preview.metadata.exportedAt)}
                </span>
              </div>
            </div>

            <div className="grid grid-cols-3 gap-2">
              {countEntries.map((item) => (
                <div key={item.label} className="rounded-lg bg-[#FAFBFD] px-2.5 py-1.5">
                  <p className="text-[10px] text-[#767E8F]">{item.label}</p>
                  <p className="font-mono text-xs font-semibold text-[#14161A]">{item.value}</p>
                </div>
              ))}
            </div>

            {preview.warnings.length > 0 && (
              <div className="space-y-1 rounded-lg border border-amber-200/80 bg-amber-50/70 px-3 py-2 text-[11px] text-amber-800">
                {preview.warnings.map((w, idx) => (
                  <p key={idx}>• {w}</p>
                ))}
              </div>
            )}

            <div className="flex justify-end gap-2">
              <button
                type="button"
                disabled={restoring}
                onClick={() => {
                  setParsedBackup(null)
                  setFileName("")
                  setPreview(null)
                  setPreviewError("")
                }}
                className={cn(BTN_SECONDARY, "h-8 px-3 text-xs")}
              >
                清除
              </button>
              <button
                type="button"
                disabled={restoring}
                onClick={() => {
                  if (mode === "replace") {
                    setConfirmReplaceOpen(true)
                  } else {
                    void executeRestore()
                  }
                }}
                className={cn(mode === "replace" ? BTN_DANGER : BTN_PRIMARY, "h-8 px-3.5 text-xs")}
              >
                {restoring ? (
                  <>
                    <LoaderCircle className="h-3.5 w-3.5 animate-spin" />
                    恢复中...
                  </>
                ) : (
                  "执行恢复"
                )}
              </button>
            </div>
          </div>
        )}
      </div>

      {confirmReplaceOpen && (
        <ConfirmDialog
          title="确认覆盖恢复"
          message="此操作将清空当前账号下的所有组合、账户、持仓、交易批次、分红、资金流水、历史快照及设置，并用备份文件完全替换。此操作不可撤销，确定继续？"
          onConfirm={() => void executeRestore()}
          onCancel={() => setConfirmReplaceOpen(false)}
        />
      )}
    </div>
  )
}
