import { useState, useEffect } from "react"
import * as api from "../../api"
import { cn } from "../../utils"
import { ACTION_PILL_DANGER, BTN_SECONDARY, INPUT_CLASS } from "../ui/styles"

export default function PasskeyManager() {
  const [credentials, setCredentials] = useState<api.WebAuthnCredentialInfo[]>([])
  const [loading, setLoading] = useState(true)
  const [registering, setRegistering] = useState(false)
  const [newName, setNewName] = useState("")
  const [error, setError] = useState("")

  const loadCredentials = async () => {
    try {
      const creds = await api.webAuthnListCredentials()
      setCredentials(creds)
    } catch (e) {
      console.error("Failed to load credentials", e)
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    let cancelled = false
    const load = async () => {
      try {
        const creds = await api.webAuthnListCredentials()
        if (!cancelled) setCredentials(creds)
      } catch (e) {
        console.error("Failed to load credentials", e)
      } finally {
        if (!cancelled) setLoading(false)
      }
    }
    void load()
    return () => {
      cancelled = true
    }
  }, [])

  const handleRegister = async () => {
    setRegistering(true)
    setError("")
    try {
      const options = await api.webAuthnRegisterStart(newName)
      const { startRegistration } = await import("@simplewebauthn/browser")
      const credential = await startRegistration({ optionsJSON: options })
      await api.webAuthnRegisterFinish(credential)
      setNewName("")
      await loadCredentials()
    } catch (e) {
      setError(e instanceof Error ? e.message : "注册Passkey失败")
    } finally {
      setRegistering(false)
    }
  }

  const handleDelete = async (id: string) => {
    try {
      await api.webAuthnDeleteCredential(id)
      await loadCredentials()
    } catch (e) {
      console.error("Failed to delete credential", e)
    }
  }

  if (loading) return null

  return (
    <div className="rounded-xl border border-[#EEF0F4] bg-[#FAFBFD]/60 p-4">
      <label className="block text-sm font-semibold text-[#14161A]">Passkey 管理</label>
      <p className="mt-1 mb-4 text-xs text-[#767E8F]">管理已注册的 Passkey 凭证</p>

      {credentials.length > 0 && (
        <div className="mb-4 space-y-2">
          {credentials.map((cred) => (
            <div
              key={cred.id}
              className="flex items-center justify-between gap-2 rounded-xl border border-[#E6E9EF] bg-white px-3.5 py-2.5"
            >
              <div className="min-w-0">
                <span className="text-sm font-medium text-[#14161A]">{cred.name || "未命名"}</span>
                <span className="mt-0.5 block text-xs text-[#767E8F] sm:mt-0 sm:ml-2 sm:inline">
                  {(() => {
                    const raw = cred.lastUsedAt
                    if (!raw) return "未使用"
                    const date =
                      typeof raw === "number"
                        ? raw > 0
                          ? new Date(raw > 1e12 ? raw : raw * 1000)
                          : null
                        : new Date(raw)
                    if (!date || Number.isNaN(date.getTime()) || date.getUTCFullYear() <= 1970) {
                      return "未使用"
                    }
                    return `上次使用: ${date.toLocaleDateString()}`
                  })()}
                </span>
              </div>
              <button
                type="button"
                onClick={() => handleDelete(cred.id)}
                className={ACTION_PILL_DANGER}
              >
                删除
              </button>
            </div>
          ))}
        </div>
      )}

      <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
        <input
          type="text"
          value={newName}
          onChange={(e) => setNewName(e.target.value)}
          placeholder="Passkey 名称（可选）"
          className={cn(INPUT_CLASS, "h-10 flex-1 sm:h-9")}
        />
        <button
          type="button"
          onClick={handleRegister}
          disabled={registering}
          className={cn(BTN_SECONDARY, "shrink-0 text-xs")}
        >
          {registering ? "注册中..." : "添加 Passkey"}
        </button>
      </div>
      {error && <p className="mt-2 text-xs text-red-600">{error}</p>}
    </div>
  )
}
