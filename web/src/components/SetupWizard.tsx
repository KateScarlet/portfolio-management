import { useState } from "react"
import { AlertCircle, Check, Database, LoaderCircle } from "lucide-react"
import * as api from "../api"
import { cn } from "../utils"
import { BTN_GHOST, BTN_PRIMARY, CARD_CLASS, INPUT_CLASS, LABEL_CLASS } from "./ui/styles"

interface SetupWizardProps {
  onComplete: () => void
}

const STEPS = [{ label: "数据库" }, { label: "连接" }, { label: "管理员" }]

export default function SetupWizard({ onComplete }: SetupWizardProps) {
  const [step, setStep] = useState(0)
  const [databaseType] = useState("postgres")
  const [databaseHost, setDatabaseHost] = useState("localhost")
  const [databasePort, setDatabasePort] = useState("5432")
  const [databaseName, setDatabaseName] = useState("portfolio")
  const [databaseUsername, setDatabaseUsername] = useState("postgres")
  const [databasePassword, setDatabasePassword] = useState("")
  const [databaseSslMode, setDatabaseSslMode] = useState("disable")
  const [adminUsername, setAdminUsername] = useState("")
  const [adminPassword, setAdminPassword] = useState("")
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState("")

  const databasePortNumber = Number(databasePort)
  const isDatabaseConnectionValid =
    databaseHost.trim() !== "" &&
    databaseName.trim() !== "" &&
    Number.isInteger(databasePortNumber) &&
    databasePortNumber >= 1 &&
    databasePortNumber <= 65535

  const handleSubmit = async () => {
    if (!adminUsername || !adminPassword) {
      setError("请填写管理员用户名和密码")
      return
    }
    if (adminPassword.length < 6) {
      setError("密码至少6位")
      return
    }

    setLoading(true)
    setError("")
    try {
      await api.submitSetup({
        databaseType,
        databaseHost,
        databasePort,
        databaseName,
        databaseUsername,
        databasePassword,
        databaseSslMode,
        username: adminUsername,
        password: adminPassword,
      })
      onComplete()
    } catch (e) {
      setError(e instanceof Error ? e.message : "配置保存失败")
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="flex min-h-dvh items-center justify-center bg-[#F4F5F7] bg-[radial-gradient(ellipse_at_top,_rgba(255,255,255,0.9),_transparent_65%)] p-4">
      <div className={cn(CARD_CLASS, "w-full max-w-lg overflow-hidden")}>
        <div className="border-b border-[#EEF0F4] px-4 py-4 sm:px-7 sm:py-5">
          <div className="flex items-center gap-3">
            <img src="/logo.svg" alt="投资组合管理" className="h-9 w-9 shrink-0" />
            <div>
              <h1 className="text-base font-semibold tracking-tight text-[#14161A]">初始配置</h1>
              <p className="mt-0.5 text-xs text-[#767E8F]">完成以下三步即可开始使用</p>
            </div>
          </div>

          <ol className="mt-5 flex items-center gap-2">
            {STEPS.map((item, idx) => {
              const isDone = idx < step
              const isCurrent = idx === step
              return (
                <li key={item.label} className="flex flex-1 items-center gap-2">
                  <div className="flex items-center gap-2">
                    <span
                      className={cn(
                        "flex h-6 w-6 shrink-0 items-center justify-center rounded-full text-[11px] font-semibold transition-colors",
                        isDone
                          ? "bg-emerald-600 text-white"
                          : isCurrent
                            ? "bg-[#14161A] text-white"
                            : "bg-[#EFF1F5] text-[#767E8F]"
                      )}
                    >
                      {isDone ? <Check className="h-3.5 w-3.5" /> : idx + 1}
                    </span>
                    <span
                      className={cn(
                        "text-xs font-medium whitespace-nowrap",
                        isCurrent || isDone ? "text-[#14161A]" : "text-[#9AA2B1]"
                      )}
                    >
                      {item.label}
                    </span>
                  </div>
                  {idx < STEPS.length - 1 && (
                    <div
                      className={cn(
                        "h-px flex-1 transition-colors",
                        isDone ? "bg-emerald-500/60" : "bg-[#E6E9EF]"
                      )}
                    />
                  )}
                </li>
              )
            })}
          </ol>
        </div>

        <div className="space-y-6 px-4 py-5 sm:px-7 sm:py-6">
          {step === 0 && (
            <>
              <div>
                <label className="mb-1 block text-sm font-semibold text-[#14161A]">
                  数据库类型
                </label>
                <p className="mb-4 text-xs text-[#767E8F]">选择用于存储资产与记录的数据库。</p>
                <button
                  type="button"
                  className="flex w-full cursor-default items-center gap-3.5 rounded-xl border border-[#14161A] bg-[#14161A] px-4 py-3.5 text-left text-white shadow-xs"
                >
                  <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-white/12">
                    <Database className="h-5 w-5" />
                  </div>
                  <div>
                    <div className="text-sm font-semibold">PostgreSQL</div>
                    <div className="mt-0.5 text-xs text-white/70">推荐，适合生产环境</div>
                  </div>
                  <span className="ml-auto flex h-5 w-5 items-center justify-center rounded-full bg-white text-[#14161A]">
                    <Check className="h-3 w-3" />
                  </span>
                </button>
              </div>

              <div className="flex justify-end border-t border-[#EEF0F4] pt-4">
                <button type="button" onClick={() => setStep(1)} className={BTN_PRIMARY}>
                  下一步
                </button>
              </div>
            </>
          )}

          {step === 1 && (
            <>
              <div>
                <label className="mb-1 block text-sm font-semibold text-[#14161A]">
                  数据库连接
                </label>
                <p className="mb-4 text-xs text-[#767E8F]">
                  填写 PostgreSQL 的连接信息，系统会自动生成连接配置。
                </p>
                <div className="space-y-3.5">
                  <div className="grid grid-cols-[1fr_5.5rem] gap-3 sm:grid-cols-[1fr_7rem]">
                    <div className="space-y-1.5">
                      <label htmlFor="database-host" className={LABEL_CLASS}>
                        主机地址
                      </label>
                      <input
                        id="database-host"
                        type="text"
                        value={databaseHost}
                        onChange={(e) => setDatabaseHost(e.target.value)}
                        placeholder="localhost"
                        autoComplete="url"
                        className={INPUT_CLASS}
                      />
                    </div>
                    <div className="space-y-1.5">
                      <label htmlFor="database-port" className={LABEL_CLASS}>
                        端口
                      </label>
                      <input
                        id="database-port"
                        type="number"
                        inputMode="numeric"
                        min="1"
                        max="65535"
                        value={databasePort}
                        onChange={(e) => setDatabasePort(e.target.value)}
                        placeholder="5432"
                        className={cn(INPUT_CLASS, "font-mono")}
                      />
                    </div>
                  </div>
                  <div className="space-y-1.5">
                    <label htmlFor="database-name" className={LABEL_CLASS}>
                      数据库名
                    </label>
                    <input
                      id="database-name"
                      type="text"
                      value={databaseName}
                      onChange={(e) => setDatabaseName(e.target.value)}
                      placeholder="portfolio"
                      className={INPUT_CLASS}
                    />
                  </div>
                  <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                    <div className="space-y-1.5">
                      <label htmlFor="database-username" className={LABEL_CLASS}>
                        数据库用户
                      </label>
                      <input
                        id="database-username"
                        type="text"
                        value={databaseUsername}
                        onChange={(e) => setDatabaseUsername(e.target.value)}
                        placeholder="postgres"
                        autoComplete="username"
                        className={INPUT_CLASS}
                      />
                    </div>
                    <div className="space-y-1.5">
                      <label htmlFor="database-password" className={LABEL_CLASS}>
                        数据库密码
                      </label>
                      <input
                        id="database-password"
                        type="password"
                        value={databasePassword}
                        onChange={(e) => setDatabasePassword(e.target.value)}
                        placeholder="未设置可留空"
                        autoComplete="current-password"
                        className={INPUT_CLASS}
                      />
                    </div>
                  </div>
                  <div className="space-y-1.5">
                    <label htmlFor="database-ssl-mode" className={LABEL_CLASS}>
                      SSL 连接
                    </label>
                    <select
                      id="database-ssl-mode"
                      value={databaseSslMode}
                      onChange={(e) => setDatabaseSslMode(e.target.value)}
                      className={INPUT_CLASS}
                    >
                      <option value="disable">关闭（本机或可信内网）</option>
                      <option value="prefer">优先使用 SSL</option>
                      <option value="require">必须使用 SSL</option>
                      <option value="verify-full">SSL 并验证证书与主机名</option>
                    </select>
                  </div>
                  <p className="text-xs text-[#767E8F]">
                    本机数据库通常可使用默认值；云数据库请按服务商提供的信息填写。
                  </p>
                </div>
              </div>

              <div className="flex items-center justify-between border-t border-[#EEF0F4] pt-4">
                <button type="button" onClick={() => setStep(0)} className={BTN_GHOST}>
                  上一步
                </button>
                <button
                  type="button"
                  onClick={() => setStep(2)}
                  disabled={!isDatabaseConnectionValid}
                  className={BTN_PRIMARY}
                >
                  下一步
                </button>
              </div>
            </>
          )}

          {step === 2 && (
            <>
              <div>
                <label className="mb-1 block text-sm font-semibold text-[#14161A]">
                  创建管理员账户
                </label>
                <p className="mb-4 text-xs text-[#767E8F]">管理员可以管理用户和系统设置。</p>
                <div className="space-y-3.5">
                  <div className="space-y-1.5">
                    <label htmlFor="admin-username" className={LABEL_CLASS}>
                      用户名
                    </label>
                    <input
                      id="admin-username"
                      type="text"
                      placeholder="用户名"
                      value={adminUsername}
                      onChange={(e) => setAdminUsername(e.target.value)}
                      className={INPUT_CLASS}
                    />
                  </div>
                  <div className="space-y-1.5">
                    <label htmlFor="admin-password" className={LABEL_CLASS}>
                      密码
                    </label>
                    <input
                      id="admin-password"
                      type="password"
                      placeholder="密码（至少6位）"
                      value={adminPassword}
                      onChange={(e) => setAdminPassword(e.target.value)}
                      className={INPUT_CLASS}
                    />
                  </div>
                </div>
              </div>

              {error && (
                <div
                  role="alert"
                  className="flex items-center gap-2 rounded-xl bg-red-50 px-3 py-2 text-xs text-red-700"
                >
                  <AlertCircle className="h-3.5 w-3.5 shrink-0" />
                  <span>{error}</span>
                </div>
              )}

              <div className="flex items-center justify-between border-t border-[#EEF0F4] pt-4">
                <button type="button" onClick={() => setStep(1)} className={BTN_GHOST}>
                  上一步
                </button>
                <button
                  type="button"
                  onClick={handleSubmit}
                  disabled={loading || !adminUsername || !adminPassword}
                  className={BTN_PRIMARY}
                >
                  {loading && <LoaderCircle className="h-4 w-4 animate-spin" />}
                  {loading ? "保存中..." : "完成配置"}
                </button>
              </div>
            </>
          )}
        </div>
      </div>
    </div>
  )
}
