import { useState } from "react"
import { Settings } from "../../types"
import * as api from "../../api"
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
        onClick={onToggle}
        className={`relative inline-flex h-5 w-9 items-center rounded-full transition-colors ${
          checked ? "bg-[#1A1A1A]" : "bg-[#E9ECEF]"
        }`}
      >
        <span
          className={`inline-block h-3.5 w-3.5 transform rounded-full bg-white transition-transform ${
            checked ? "translate-x-4.5" : "translate-x-0.5"
          }`}
        />
      </button>
    )
  }
  return (
    <button
      onClick={onToggle}
      className={`relative inline-flex h-6 w-11 items-center rounded-full transition-colors ${
        checked ? "bg-[#1A1A1A]" : "bg-[#E9ECEF]"
      }`}
    >
      <span
        className={`inline-block h-4 w-4 transform rounded-full bg-white transition-transform ${
          checked ? "translate-x-6" : "translate-x-1"
        }`}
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
    <>
      <div className="flex items-center gap-2">
        <select
          value={testType}
          onChange={(e) => onChangeTestType(e.target.value as NotifyTestType)}
          className="px-2 py-1.5 text-xs border border-[#E9ECEF] rounded-lg focus:outline-none focus:ring-1 focus:ring-[#1A1A1A]"
        >
          <option value="connection">测试连接</option>
          <option value="price">价格波动告警</option>
          <option value="drift">配比偏离提醒</option>
          <option value="summary">组合摘要</option>
        </select>
        <button
          onClick={onSend}
          disabled={testing}
          className="px-3 py-1.5 text-xs text-[#1A1A1A] border border-[#E9ECEF] rounded-lg hover:bg-[#F1F3F5] transition-colors disabled:opacity-50"
        >
          {testing ? "发送中..." : "发送测试"}
        </button>
      </div>
      {testResult && (
        <span className={`text-xs ${testResult.success ? "text-green-600" : "text-red-500"}`}>
          {testResult.message}
        </span>
      )}
    </>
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
    <div>
      <div className="flex items-center justify-between mb-4">
        <div>
          <label className="block text-sm font-medium text-[#1A1A1A]">Telegram 通知</label>
          <p className="text-xs text-[#6C757D] mt-1">通过 Telegram Bot 接收投资组合管理通知</p>
        </div>
        <ToggleSwitch
          checked={draft.telegramEnabled}
          onToggle={() => onChange({ telegramEnabled: !draft.telegramEnabled })}
        />
      </div>

      {draft.telegramEnabled && (
        <div className="space-y-4 mt-4">
          <div>
            <label className="block text-xs font-medium text-[#6C757D] mb-1">Bot Token</label>
            <input
              type="password"
              value={draft.telegramBotToken}
              onChange={(e) => onChange({ telegramBotToken: e.target.value })}
              placeholder="从 @BotFather 获取"
              className="w-full px-3 py-2 text-sm border border-[#E9ECEF] rounded-lg focus:outline-none focus:ring-2 focus:ring-[#1A1A1A] focus:border-transparent"
            />
          </div>

          <div>
            <label className="block text-xs font-medium text-[#6C757D] mb-1">Chat ID</label>
            <input
              type="text"
              value={draft.telegramChatID}
              onChange={(e) => onChange({ telegramChatID: e.target.value })}
              placeholder="发送 /start 给 @userinfobot 获取"
              className="w-full px-3 py-2 text-sm border border-[#E9ECEF] rounded-lg focus:outline-none focus:ring-2 focus:ring-[#1A1A1A] focus:border-transparent"
            />
          </div>

          <TestControls
            testType={testType}
            onChangeTestType={setTestType}
            testing={testing}
            testResult={testResult}
            onSend={handleTelegramTest}
          />

          <div className="space-y-3 pt-2">
            <label className="block text-xs font-medium text-[#6C757D]">通知类型</label>

            <div className="flex items-center justify-between">
              <div>
                <span className="text-sm text-[#1A1A1A]">价格大幅波动</span>
                <div className="flex items-center gap-2 mt-1">
                  <span className="text-xs text-[#6C757D]">阈值:</span>
                  <input
                    type="number"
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
                    className="w-12 px-2 py-1 text-xs text-center border border-[#E9ECEF] rounded focus:outline-none focus:ring-1 focus:ring-[#1A1A1A]"
                  />
                  <span className="text-xs text-[#6C757D]">%</span>
                </div>
              </div>
              <ToggleSwitch
                size="sm"
                checked={draft.telegramPriceAlert}
                onToggle={() => onChange({ telegramPriceAlert: !draft.telegramPriceAlert })}
              />
            </div>

            <div className="flex items-center justify-between">
              <span className="text-sm text-[#1A1A1A]">配比偏离提醒</span>
              <ToggleSwitch
                size="sm"
                checked={draft.telegramDriftAlert}
                onToggle={() => onChange({ telegramDriftAlert: !draft.telegramDriftAlert })}
              />
            </div>

            <div className="flex items-center justify-between">
              <span className="text-sm text-[#1A1A1A]">定期组合摘要</span>
              <select
                value={draft.telegramSummaryInterval}
                onChange={(e) => onChange({ telegramSummaryInterval: e.target.value })}
                className="px-2 py-1 text-xs border border-[#E9ECEF] rounded focus:outline-none focus:ring-1 focus:ring-[#1A1A1A]"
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

      {/* Bark 通知 */}
      <div className="border-t border-[#E9ECEF] pt-4 mt-4">
        <div className="flex items-center justify-between mb-4">
          <div>
            <label className="block text-sm font-medium text-[#1A1A1A]">Bark 通知</label>
            <p className="text-xs text-[#6C757D] mt-1">通过 Bark iOS App 接收推送通知</p>
          </div>
          <ToggleSwitch
            checked={draft.barkEnabled}
            onToggle={() => onChange({ barkEnabled: !draft.barkEnabled })}
          />
        </div>

        {draft.barkEnabled && (
          <div className="space-y-4 mt-4">
            <div>
              <label className="block text-xs font-medium text-[#6C757D] mb-1">Device Key</label>
              <input
                type="password"
                value={draft.barkDeviceKey}
                onChange={(e) => onChange({ barkDeviceKey: e.target.value })}
                placeholder="从 Bark iOS App 获取"
                className="w-full px-3 py-2 text-sm border border-[#E9ECEF] rounded-lg focus:outline-none focus:ring-2 focus:ring-[#1A1A1A] focus:border-transparent"
              />
            </div>

            <div>
              <label className="block text-xs font-medium text-[#6C757D] mb-1">Server URL</label>
              <input
                type="text"
                value={draft.barkServerURL}
                onChange={(e) => onChange({ barkServerURL: e.target.value })}
                placeholder="默认 https://api.day.app，可自建"
                className="w-full px-3 py-2 text-sm border border-[#E9ECEF] rounded-lg focus:outline-none focus:ring-2 focus:ring-[#1A1A1A] focus:border-transparent"
              />
            </div>

            <TestControls
              testType={barkTestType}
              onChangeTestType={setBarkTestType}
              testing={barkTesting}
              testResult={barkTestResult}
              onSend={handleBarkTest}
            />

            <div className="space-y-3 pt-2">
              <label className="block text-xs font-medium text-[#6C757D]">通知类型</label>

              <div className="flex items-center justify-between">
                <div>
                  <span className="text-sm text-[#1A1A1A]">价格大幅波动</span>
                  <div className="flex items-center gap-2 mt-1">
                    <span className="text-xs text-[#6C757D]">阈值:</span>
                    <input
                      type="number"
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
                      className="w-12 px-2 py-1 text-xs text-center border border-[#E9ECEF] rounded focus:outline-none focus:ring-1 focus:ring-[#1A1A1A]"
                    />
                    <span className="text-xs text-[#6C757D]">%</span>
                  </div>
                </div>
                <ToggleSwitch
                  size="sm"
                  checked={draft.barkPriceAlert}
                  onToggle={() => onChange({ barkPriceAlert: !draft.barkPriceAlert })}
                />
              </div>

              <div className="flex items-center justify-between">
                <span className="text-sm text-[#1A1A1A]">配比偏离提醒</span>
                <ToggleSwitch
                  size="sm"
                  checked={draft.barkDriftAlert}
                  onToggle={() => onChange({ barkDriftAlert: !draft.barkDriftAlert })}
                />
              </div>

              <div className="flex items-center justify-between">
                <span className="text-sm text-[#1A1A1A]">定期组合摘要</span>
                <select
                  value={draft.barkSummaryInterval}
                  onChange={(e) => onChange({ barkSummaryInterval: e.target.value })}
                  className="px-2 py-1 text-xs border border-[#E9ECEF] rounded focus:outline-none focus:ring-1 focus:ring-[#1A1A1A]"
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
