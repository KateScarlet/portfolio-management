import { useState } from "react"
import { Settings } from "../../types"
import * as api from "../../api"
import { cn } from "../../utils"
import { BTN_SECONDARY, INPUT_CLASS, INPUT_COMPACT_CLASS, LABEL_CLASS } from "../ui/styles"
import { NotifyTestResult, SUMMARY_INTERVALS } from "./constants"

interface NotifySectionProps {
  draft: Settings
  onChange: (patch: Partial<Settings>) => void
  portfolioId: string
}

type NotifyTestType = "connection" | "price" | "drift" | "summary"

function ToggleSwitch({
  checked,
  onToggle,
  size = "md",
}: {
  checked: boolean
  onToggle: () => void
  size?: "sm" | "md"
}) {
  if (size === "sm") {
    return (
      <button
        type="button"
        onClick={onToggle}
        className={cn(
          "relative inline-flex h-5 w-9 shrink-0 items-center rounded-full transition-colors",
          checked ? "bg-[#14161A]" : "bg-[#DCE0E8]"
        )}
      >
        <span
          className={cn(
            "inline-block h-3.5 w-3.5 transform rounded-full bg-white shadow-xs transition-transform",
            checked ? "translate-x-4.5" : "translate-x-0.5"
          )}
        />
      </button>
    )
  }
  return (
    <button
      type="button"
      onClick={onToggle}
      className={cn(
        "relative inline-flex h-6 w-11 shrink-0 items-center rounded-full transition-colors",
        checked ? "bg-[#14161A]" : "bg-[#DCE0E8]"
      )}
    >
      <span
        className={cn(
          "inline-block h-4 w-4 transform rounded-full bg-white shadow-xs transition-transform",
          checked ? "translate-x-6" : "translate-x-1"
        )}
      />
    </button>
  )
}

function TestControls({
  testType,
  onChangeTestType,
  testing,
  testResult,
  onSend,
}: {
  testType: NotifyTestType
  onChangeTestType: (next: NotifyTestType) => void
  testing: boolean
  testResult: NotifyTestResult | null
  onSend: () => void
}) {
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center gap-2">
        <select
          value={testType}
          onChange={(e) => onChangeTestType(e.target.value as NotifyTestType)}
          className={cn(INPUT_COMPACT_CLASS, "min-w-36 flex-1 text-xs sm:flex-none")}
        >
          <option value="connection">测试连接</option>
          <option value="price">价格波动告警</option>
          <option value="drift">配比偏离提醒</option>
          <option value="summary">组合摘要</option>
        </select>
        <button
          type="button"
          onClick={onSend}
          disabled={testing}
          className={cn(BTN_SECONDARY, "h-9 px-3 text-xs")}
        >
          {testing ? "发送中..." : "发送测试"}
        </button>
      </div>
      {testResult && (
        <p
          className={cn(
            "text-xs font-medium",
            testResult.success ? "text-emerald-600" : "text-red-600"
          )}
        >
          {testResult.message}
        </p>
      )}
    </div>
  )
}

const TEST_TYPE_LABELS: Record<"price" | "drift" | "summary", string> = {
  price: "价格告警",
  drift: "配比偏离",
  summary: "组合摘要",
}

export default function NotifySection({ draft, onChange, portfolioId }: NotifySectionProps) {
  const [testing, setTesting] = useState(false)
  const [testResult, setTestResult] = useState<NotifyTestResult | null>(null)
  const [testType, setTestType] = useState<NotifyTestType>("connection")
  const [barkTesting, setBarkTesting] = useState(false)
  const [barkTestResult, setBarkTestResult] = useState<NotifyTestResult | null>(null)
  const [barkTestType, setBarkTestType] = useState<NotifyTestType>("connection")

  const handleTelegramTest = async () => {
    if (!draft.telegramBotToken || !draft.telegramChatID) {
      setTestResult({ success: false, message: "请先填写 Bot Token 和 Chat ID" })
      return
    }
    setTesting(true)
    setTestResult(null)
    try {
      if (testType === "connection") {
        const result = await api.testTelegramConnection(
          draft.telegramBotToken,
          draft.telegramChatID
        )
        if (result.success) {
          setTestResult({ success: true, message: `连接成功！Bot: @${result.botName}` })
        } else {
          setTestResult({ success: false, message: result.error || "连接失败" })
        }
      } else {
        const result = await api.testTelegramMessage(
          draft.telegramBotToken,
          draft.telegramChatID,
          testType,
          portfolioId
        )
        if (result.success) {
          setTestResult({ success: true, message: `已发送${TEST_TYPE_LABELS[testType]}测试消息` })
        } else {
          setTestResult({ success: false, message: result.error || "发送失败" })
        }
      }
    } catch (e) {
      const prefix = testType === "connection" ? "连接失败: " : "发送失败: "
      setTestResult({
        success: false,
        message: prefix + (e instanceof Error ? e.message : "未知错误"),
      })
    } finally {
      setTesting(false)
    }
  }

  const handleBarkTest = async () => {
    if (!draft.barkDeviceKey) {
      setBarkTestResult({ success: false, message: "请先填写 Device Key" })
      return
    }
    setBarkTesting(true)
    setBarkTestResult(null)
    try {
      if (barkTestType === "connection") {
        const result = await api.testBarkConnection(draft.barkDeviceKey, draft.barkServerURL)
        if (result.success) {
          setBarkTestResult({ success: true, message: "连接成功！" })
        } else {
          setBarkTestResult({ success: false, message: result.error || "连接失败" })
        }
      } else {
        const result = await api.testBarkMessage(
          draft.barkDeviceKey,
          draft.barkServerURL,
          barkTestType,
          portfolioId
        )
        if (result.success) {
          setBarkTestResult({
            success: true,
            message: `已发送${TEST_TYPE_LABELS[barkTestType]}测试消息`,
          })
        } else {
          setBarkTestResult({ success: false, message: result.error || "发送失败" })
        }
      }
    } catch (e) {
      const prefix = barkTestType === "connection" ? "连接失败: " : "发送失败: "
      setBarkTestResult({
        success: false,
        message: prefix + (e instanceof Error ? e.message : "未知错误"),
      })
    } finally {
      setBarkTesting(false)
    }
  }

  return (
    <div className="space-y-4">
      <div className="rounded-xl border border-[#EEF0F4] bg-[#FAFBFD]/60 p-4">
        <div className="flex items-center justify-between gap-4">
          <div>
            <label className="block text-sm font-semibold text-[#14161A]">Telegram 通知</label>
            <p className="mt-1 text-xs text-[#767E8F]">通过 Telegram Bot 接收投资组合管理通知</p>
          </div>
          <ToggleSwitch
            checked={draft.telegramEnabled}
            onToggle={() => onChange({ telegramEnabled: !draft.telegramEnabled })}
          />
        </div>

        {draft.telegramEnabled && (
          <div className="mt-4 space-y-4 border-t border-[#EEF0F4] pt-4">
            <div>
              <label className={cn(LABEL_CLASS, "mb-1.5")}>Bot Token</label>
              <input
                type="password"
                value={draft.telegramBotToken}
                onChange={(e) => onChange({ telegramBotToken: e.target.value })}
                placeholder="从 @BotFather 获取"
                className={INPUT_CLASS}
              />
            </div>

            <div>
              <label className={cn(LABEL_CLASS, "mb-1.5")}>Chat ID</label>
              <input
                type="text"
                value={draft.telegramChatID}
                onChange={(e) => onChange({ telegramChatID: e.target.value })}
                placeholder="发送 /start 给 @userinfobot 获取"
                className={INPUT_CLASS}
              />
            </div>

            <TestControls
              testType={testType}
              onChangeTestType={setTestType}
              testing={testing}
              testResult={testResult}
              onSend={handleTelegramTest}
            />

            <div className="space-y-3 border-t border-[#EEF0F4] pt-3">
              <label className={LABEL_CLASS}>通知类型</label>

              <div className="flex items-center justify-between gap-3">
                <div>
                  <span className="text-sm text-[#14161A]">价格大幅波动</span>
                  <div className="mt-1 flex items-center gap-2">
                    <span className="text-xs text-[#767E8F]">阈值:</span>
                    <input
                      type="number"
                      inputMode="numeric"
                      min="1"
                      max="50"
                      value={draft.telegramPriceThreshold}
                      onChange={(e) =>
                        onChange({
                          telegramPriceThreshold: Math.max(
                            1,
                            Math.min(50, Number(e.target.value) || 1)
                          ),
                        })
                      }
                      className={cn(INPUT_COMPACT_CLASS, "h-7 w-14 text-center font-mono text-xs")}
                    />
                    <span className="text-xs text-[#767E8F]">%</span>
                  </div>
                </div>
                <ToggleSwitch
                  size="sm"
                  checked={draft.telegramPriceAlert}
                  onToggle={() => onChange({ telegramPriceAlert: !draft.telegramPriceAlert })}
                />
              </div>

              <div className="flex items-center justify-between gap-3">
                <span className="text-sm text-[#14161A]">配比偏离提醒</span>
                <ToggleSwitch
                  size="sm"
                  checked={draft.telegramDriftAlert}
                  onToggle={() => onChange({ telegramDriftAlert: !draft.telegramDriftAlert })}
                />
              </div>

              <div className="flex items-center justify-between gap-3">
                <span className="text-sm text-[#14161A]">定期组合摘要</span>
                <select
                  value={draft.telegramSummaryInterval}
                  onChange={(e) => onChange({ telegramSummaryInterval: e.target.value })}
                  className={cn(INPUT_COMPACT_CLASS, "h-8 text-xs")}
                >
                  {SUMMARY_INTERVALS.map((opt) => (
                    <option key={opt.value} value={opt.value}>
                      {opt.label}
                    </option>
                  ))}
                </select>
              </div>
            </div>
          </div>
        )}
      </div>

      {/* Bark 通知 */}
      <div className="rounded-xl border border-[#EEF0F4] bg-[#FAFBFD]/60 p-4">
        <div className="flex items-center justify-between gap-4">
          <div>
            <label className="block text-sm font-semibold text-[#14161A]">Bark 通知</label>
            <p className="mt-1 text-xs text-[#767E8F]">通过 Bark iOS App 接收推送通知</p>
          </div>
          <ToggleSwitch
            checked={draft.barkEnabled}
            onToggle={() => onChange({ barkEnabled: !draft.barkEnabled })}
          />
        </div>

        {draft.barkEnabled && (
          <div className="mt-4 space-y-4 border-t border-[#EEF0F4] pt-4">
            <div>
              <label className={cn(LABEL_CLASS, "mb-1.5")}>Device Key</label>
              <input
                type="password"
                value={draft.barkDeviceKey}
                onChange={(e) => onChange({ barkDeviceKey: e.target.value })}
                placeholder="从 Bark iOS App 获取"
                className={INPUT_CLASS}
              />
            </div>

            <div>
              <label className={cn(LABEL_CLASS, "mb-1.5")}>Server URL</label>
              <input
                type="text"
                value={draft.barkServerURL}
                onChange={(e) => onChange({ barkServerURL: e.target.value })}
                placeholder="默认 https://api.day.app，可自建"
                className={INPUT_CLASS}
              />
            </div>

            <TestControls
              testType={barkTestType}
              onChangeTestType={setBarkTestType}
              testing={barkTesting}
              testResult={barkTestResult}
              onSend={handleBarkTest}
            />

            <div className="space-y-3 border-t border-[#EEF0F4] pt-3">
              <label className={LABEL_CLASS}>通知类型</label>

              <div className="flex items-center justify-between gap-3">
                <div>
                  <span className="text-sm text-[#14161A]">价格大幅波动</span>
                  <div className="mt-1 flex items-center gap-2">
                    <span className="text-xs text-[#767E8F]">阈值:</span>
                    <input
                      type="number"
                      inputMode="numeric"
                      min="1"
                      max="50"
                      value={draft.barkPriceThreshold}
                      onChange={(e) =>
                        onChange({
                          barkPriceThreshold: Math.max(
                            1,
                            Math.min(50, Number(e.target.value) || 1)
                          ),
                        })
                      }
                      className={cn(INPUT_COMPACT_CLASS, "h-7 w-14 text-center font-mono text-xs")}
                    />
                    <span className="text-xs text-[#767E8F]">%</span>
                  </div>
                </div>
                <ToggleSwitch
                  size="sm"
                  checked={draft.barkPriceAlert}
                  onToggle={() => onChange({ barkPriceAlert: !draft.barkPriceAlert })}
                />
              </div>

              <div className="flex items-center justify-between gap-3">
                <span className="text-sm text-[#14161A]">配比偏离提醒</span>
                <ToggleSwitch
                  size="sm"
                  checked={draft.barkDriftAlert}
                  onToggle={() => onChange({ barkDriftAlert: !draft.barkDriftAlert })}
                />
              </div>

              <div className="flex items-center justify-between gap-3">
                <span className="text-sm text-[#14161A]">定期组合摘要</span>
                <select
                  value={draft.barkSummaryInterval}
                  onChange={(e) => onChange({ barkSummaryInterval: e.target.value })}
                  className={cn(INPUT_COMPACT_CLASS, "h-8 text-xs")}
                >
                  {SUMMARY_INTERVALS.map((opt) => (
                    <option key={opt.value} value={opt.value}>
                      {opt.label}
                    </option>
                  ))}
                </select>
              </div>
            </div>
          </div>
        )}
      </div>
    </div>
  )
}
