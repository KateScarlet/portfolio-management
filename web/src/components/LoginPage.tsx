import { useState, useEffect } from "react"
import { AlertCircle, Globe, KeyRound, LoaderCircle } from "lucide-react"
import * as api from "../api"
import { cn } from "../utils"
import { BTN_PRIMARY, BTN_SECONDARY, CARD_CLASS, INPUT_CLASS, LABEL_CLASS } from "./ui/styles"

interface LoginPageProps {
  onLogin: () => void
}

export default function LoginPage({ onLogin }: LoginPageProps) {
  const [username, setUsername] = useState("")
  const [password, setPassword] = useState("")
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState("")
  const [oidcEnabled, setOidcEnabled] = useState(false)
  const [webauthnEnabled, setWebauthnEnabled] = useState(false)

  useEffect(() => {
    fetch("/api/auth/oidc/status")
      .then((res) => res.json())
      .then((data) => setOidcEnabled(data.enabled))
      .catch(() => {})
    fetch("/api/webauthn/status")
      .then((res) => res.json())
      .then((data) => setWebauthnEnabled(data.enabled))
      .catch(() => {})
  }, [])

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!username || !password) {
      setError("请输入用户名和密码")
      return
    }

    setLoading(true)
    setError("")
    try {
      await api.login(username, password)
      onLogin()
    } catch (e) {
      setError(e instanceof Error ? e.message : "登录失败")
    } finally {
      setLoading(false)
    }
  }

  const handlePasskeyLogin = async () => {
    setLoading(true)
    setError("")
    try {
      const options = await api.webAuthnLoginStart()
      const { startAuthentication } = await import("@simplewebauthn/browser")
      const credential = await startAuthentication({ optionsJSON: options })
      await api.webAuthnLoginFinish(credential)
      onLogin()
    } catch (e) {
      setError(e instanceof Error ? e.message : "Passkey登录失败")
    } finally {
      setLoading(false)
    }
  }

  const showDivider = oidcEnabled || webauthnEnabled

  return (
    <div className="flex min-h-screen items-center justify-center bg-[#F4F5F7] bg-[radial-gradient(ellipse_at_top,_rgba(255,255,255,0.9),_transparent_65%)] p-4">
      <div className={cn(CARD_CLASS, "w-full max-w-[400px] p-7 sm:p-8")}>
        <div className="mb-6">
          <div className="mb-3 flex items-center gap-3">
            <img src="/logo.svg" alt="投资组合管理" className="h-9 w-9 shrink-0" />
            <div>
              <h1 className="text-lg font-semibold tracking-tight text-[#14161A]">投资组合管理</h1>
              <p className="text-xs text-[#767E8F]">请登录以继续管理资产</p>
            </div>
          </div>
        </div>

        <form onSubmit={handleSubmit} className="space-y-4">
          <div className="space-y-1.5">
            <label htmlFor="login-username" className={LABEL_CLASS}>
              用户名
            </label>
            <input
              id="login-username"
              type="text"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              autoFocus
              autoComplete="username"
              placeholder="请输入用户名"
              className={INPUT_CLASS}
            />
          </div>

          <div className="space-y-1.5">
            <label htmlFor="login-password" className={LABEL_CLASS}>
              密码
            </label>
            <input
              id="login-password"
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              autoComplete="current-password"
              placeholder="请输入密码"
              className={INPUT_CLASS}
            />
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

          <button type="submit" disabled={loading} className={cn(BTN_PRIMARY, "h-10 w-full")}>
            {loading && <LoaderCircle className="h-4 w-4 animate-spin" />}
            {loading ? "登录中..." : "登录"}
          </button>

          {showDivider && (
            <div className="relative py-1">
              <div className="absolute inset-0 flex items-center">
                <div className="w-full border-t border-[#EEF0F4]" />
              </div>
              <div className="relative flex justify-center text-[11px]">
                <span className="bg-white px-2.5 text-[#9AA2B1]">或使用其他方式</span>
              </div>
            </div>
          )}

          {webauthnEnabled && window.PublicKeyCredential !== undefined && (
            <button
              type="button"
              onClick={handlePasskeyLogin}
              disabled={loading}
              className={cn(BTN_SECONDARY, "h-10 w-full")}
            >
              <KeyRound className="h-4 w-4" />
              Passkey 登录
            </button>
          )}

          {oidcEnabled && (
            <a href="/api/auth/oidc" className={cn(BTN_SECONDARY, "h-10 w-full")}>
              <Globe className="h-4 w-4" />
              SSO 登录
            </a>
          )}
        </form>
      </div>
    </div>
  )
}
