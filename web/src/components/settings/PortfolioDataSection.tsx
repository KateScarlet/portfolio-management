import { useRef, useState } from "react"
import { AlertCircle, Download, FileSpreadsheet, LoaderCircle, Upload } from "lucide-react"
import { CSVImportResult, CsvExportType } from "../../types"
import * as api from "../../api"
import { cn } from "../../utils"
import { useToast } from "../toast-context"
import { BADGE_BUY, BADGE_NEUTRAL, BADGE_SELL, BTN_PRIMARY, BTN_SECONDARY } from "../ui/styles"

interface PortfolioDataSectionProps {
  portfolioId: string
  onImported?: () => void | Promise<void>
}

const EXPORT_OPTIONS: { type: CsvExportType; label: string; desc: string }[] = [
  { type: "holdings", label: "持仓明细", desc: "当前持仓与成本市值" },
  { type: "lots", label: "交易批次", desc: "买入/卖出批次记录" },
  { type: "transactions", label: "资金流水", desc: "转入、转出与兑换" },
  { type: "dividends", label: "分红记录", desc: "现金分红与再投资" },
  { type: "records", label: "历史快照", desc: "净值与资产占比序列" },
]

export default function PortfolioDataSection({
  portfolioId,
  onImported,
}: PortfolioDataSectionProps) {
  const { showToast } = useToast()
  const fileInputRef = useRef<HTMLInputElement>(null)
  const [exportingType, setExportingType] = useState<CsvExportType | "template" | null>(null)
  const [autoCreateAccounts, setAutoCreateAccounts] = useState(true)
  const [csvText, setCsvText] = useState<string>("")
  const [fileName, setFileName] = useState("")
  const [preview, setPreview] = useState<CSVImportResult | null>(null)
  const [previewError, setPreviewError] = useState("")
  const [previewing, setPreviewing] = useState(false)
  const [importing, setImporting] = useState(false)

  const handleExport = async (type: CsvExportType, label: string) => {
    setExportingType(type)
    try {
      await api.downloadPortfolioCSV(portfolioId, type)
      showToast(`已导出${label} CSV`, "success")
    } catch (e) {
      showToast(e instanceof Error ? e.message : `导出${label}失败`, "error")
    } finally {
      setExportingType(null)
    }
  }

  const handleDownloadTemplate = async () => {
    setExportingType("template")
    try {
      await api.downloadHoldingsCSVTemplate(portfolioId)
      showToast("已下载持仓导入模板", "success")
    } catch (e) {
      showToast(e instanceof Error ? e.message : "下载模板失败", "error")
    } finally {
      setExportingType(null)
    }
  }

  const runDryRunPreview = async (content: string, autoCreate: boolean) => {
    setPreviewing(true)
    setPreviewError("")
    try {
      const res = await api.importHoldingsCSV(portfolioId, {
        csv: content,
        dryRun: true,
        autoCreateAccounts: autoCreate,
      })
      setPreview(res)
    } catch (e) {
      setPreview(null)
      setPreviewError(e instanceof Error ? e.message : "CSV 预览失败")
    } finally {
      setPreviewing(false)
    }
  }

  const handleFileChange = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    e.target.value = ""
    if (!file) return
    try {
      const content = await file.text()
      setCsvText(content)
      setFileName(file.name)
      await runDryRunPreview(content, autoCreateAccounts)
    } catch (err) {
      setPreview(null)
      setPreviewError(err instanceof Error ? err.message : "读取文件失败")
    }
  }

  const handleToggleAutoCreate = async (checked: boolean) => {
    setAutoCreateAccounts(checked)
    if (csvText) {
      await runDryRunPreview(csvText, checked)
    }
  }

  const handleCommitImport = async () => {
    if (!csvText || !preview || preview.errorCount > 0 || preview.validRows === 0) return
    setImporting(true)
    try {
      const res = await api.importHoldingsCSV(portfolioId, {
        csv: csvText,
        dryRun: false,
        autoCreateAccounts,
      })
      showToast(`导入成功：新增 ${res.createCount} 项，合并 ${res.mergeCount} 项`, "success")
      setCsvText("")
      setFileName("")
      setPreview(null)
      setPreviewError("")
      await onImported?.()
    } catch (e) {
      showToast(e instanceof Error ? e.message : "CSV 导入失败", "error")
    } finally {
      setImporting(false)
    }
  }

  return (
    <div className="space-y-4">
      {/* CSV Export Card */}
      <div className="rounded-xl border border-[#EEF0F4] bg-[#FAFBFD]/60 p-4">
        <div className="flex items-center gap-2 text-sm font-semibold text-[#14161A]">
          <FileSpreadsheet className="h-4 w-4 text-[#5A6272]" />
          <span>CSV 数据导出</span>
        </div>
        <p className="mt-1 mb-3.5 text-xs text-[#767E8F]">
          导出当前组合的 UTF-8 Excel 兼容 CSV 文件（已内置公式注入防护）。
        </p>

        <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
          {EXPORT_OPTIONS.map((opt) => (
            <button
              key={opt.type}
              type="button"
              disabled={exportingType !== null}
              onClick={() => void handleExport(opt.type, opt.label)}
              className="flex items-center justify-between gap-2 rounded-xl border border-[#DCE0E8] bg-white px-3 py-2.5 text-left transition-all hover:border-[#BFC6D2] hover:bg-[#F8F9FB] disabled:opacity-50"
            >
              <div className="min-w-0">
                <p className="text-xs font-semibold text-[#14161A]">{opt.label}</p>
                <p className="mt-0.5 text-[11px] text-[#767E8F]">{opt.desc}</p>
              </div>
              {exportingType === opt.type ? (
                <LoaderCircle className="h-4 w-4 shrink-0 animate-spin text-[#5A6272]" />
              ) : (
                <Download className="h-4 w-4 shrink-0 text-[#5A6272]" />
              )}
            </button>
          ))}
        </div>
      </div>

      {/* Holdings CSV Import Card */}
      <div className="space-y-3 rounded-xl border border-[#EEF0F4] bg-[#FAFBFD]/60 p-4">
        <div>
          <p className="text-sm font-semibold text-[#14161A]">持仓 CSV 批量导入</p>
          <p className="mt-1 text-xs text-[#767E8F]">
            支持导入持仓明细导出的 CSV 或标准模板，仅写入持仓与批次记录，不会扣减可用资金。
          </p>
        </div>

        <label className="flex items-center gap-2 text-xs text-[#4B5262]">
          <input
            type="checkbox"
            checked={autoCreateAccounts}
            onChange={(e) => void handleToggleAutoCreate(e.target.checked)}
            className="h-4 w-4 rounded border-[#DCE0E8] accent-[#14161A]"
          />
          <span>自动创建不存在的账户</span>
        </label>

        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            disabled={exportingType !== null}
            onClick={() => void handleDownloadTemplate()}
            className={cn(BTN_SECONDARY, "h-9 px-3 text-xs sm:h-8")}
          >
            {exportingType === "template" ? (
              <LoaderCircle className="h-3.5 w-3.5 animate-spin" />
            ) : (
              <Download className="h-3.5 w-3.5" />
            )}
            下载模板
          </button>

          <input
            ref={fileInputRef}
            type="file"
            accept=".csv,text/csv"
            aria-label="选择持仓 CSV 文件"
            onChange={(e) => void handleFileChange(e)}
            className="hidden"
          />
          <button
            type="button"
            disabled={previewing || importing}
            onClick={() => fileInputRef.current?.click()}
            className={cn(BTN_SECONDARY, "h-9 px-3 text-xs sm:h-8")}
          >
            {previewing ? (
              <LoaderCircle className="h-3.5 w-3.5 animate-spin" />
            ) : (
              <Upload className="h-3.5 w-3.5" />
            )}
            选择 CSV 文件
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
          <div className="space-y-2.5 rounded-xl border border-[#E6E9EF] bg-white p-3 text-xs">
            <div className="flex flex-wrap items-center gap-2">
              <span className={BADGE_NEUTRAL}>总计 {preview.totalRows} 行</span>
              <span className={BADGE_BUY}>新增 {preview.createCount}</span>
              <span className={BADGE_NEUTRAL}>合并 {preview.mergeCount}</span>
              {preview.errorCount > 0 && (
                <span className={BADGE_SELL}>异常 {preview.errorCount}</span>
              )}
            </div>

            {preview.newAccounts.length > 0 && (
              <p className="text-[11px] text-[#5A6272]">
                将自动创建账户：
                <span className="font-medium text-[#14161A]">{preview.newAccounts.join("、")}</span>
              </p>
            )}

            <div className="max-h-48 divide-y divide-[#F1F3F6] overflow-y-auto rounded-lg border border-[#EEF0F4]">
              {preview.rows.map((row) => (
                <div
                  key={row.rowNumber}
                  className="flex flex-wrap items-center justify-between gap-2 px-2.5 py-2"
                >
                  <div className="flex min-w-0 items-center gap-2">
                    <span className="font-mono text-[10px] text-[#9AA2B1]">#{row.rowNumber}</span>
                    <span
                      className={
                        row.action === "error"
                          ? BADGE_SELL
                          : row.action === "merge"
                            ? BADGE_NEUTRAL
                            : BADGE_BUY
                      }
                    >
                      {row.action === "error" ? "异常" : row.action === "merge" ? "合并" : "新增"}
                    </span>
                    <span className="truncate font-mono text-[#14161A]">
                      {row.symbol || row.name || "-"}
                    </span>
                    {row.symbol && row.name && (
                      <span className="truncate text-[#767E8F]">{row.name}</span>
                    )}
                  </div>
                  <div className="shrink-0 text-right">
                    {row.error ? (
                      <span className="text-[11px] text-red-600">{row.error}</span>
                    ) : (
                      <span className="font-mono text-[11px] text-[#5A6272]">
                        {row.shares !== "0" ? `${row.shares} 份 · ` : ""}
                        {row.currency} {row.value}
                      </span>
                    )}
                  </div>
                </div>
              ))}
            </div>

            <div className="flex justify-end gap-2 pt-1">
              <button
                type="button"
                disabled={importing}
                onClick={() => {
                  setCsvText("")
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
                disabled={preview.errorCount > 0 || preview.validRows === 0 || importing}
                onClick={() => void handleCommitImport()}
                className={cn(BTN_PRIMARY, "h-8 px-3.5 text-xs")}
              >
                {importing ? (
                  <>
                    <LoaderCircle className="h-3.5 w-3.5 animate-spin" />
                    导入中...
                  </>
                ) : (
                  "确认导入"
                )}
              </button>
            </div>
          </div>
        )}
      </div>
    </div>
  )
}
