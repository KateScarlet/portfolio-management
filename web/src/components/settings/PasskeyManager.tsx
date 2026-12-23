import { useState, useEffect } from "react"
import * as api from "../../api"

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
    <div>
      <label className="block text-sm font-medium text-[#1A1A1A] mb-1">Passkey 管理</label>
      <p className="text-xs text-[#6C757D] mb-4">管理已注册的 Passkey 凭证</p>

      {credentials.length > 0 && (
        <div className="space-y-2 mb-4">
          {credentials.map((cred) => (
            <div
              key={cred.id}
              className="flex items-center justify-between py-2 px-3 bg-[#F8F9FA] rounded-lg"
            >
              <div>
                <span className="text-sm text-[#1A1A1A]">{cred.name || "未命名"}</span>
                <span className="text-xs text-[#6C757D] ml-2">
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
                onClick={() => handleDelete(cred.id)}
                className="text-xs text-red-500 hover:text-red-700"
              >
                删除
              </button>
            </div>
          ))}
        </div>
      )}

      <div className="flex items-center gap-2">
        <input
          type="text"
          value={newName}
          onChange={(e) => setNewName(e.target.value)}
          placeholder="Passkey 名称（可选）"
          className="flex-1 px-3 py-1.5 text-sm border border-[#E9ECEF] rounded-lg focus:outline-none focus:ring-2 focus:ring-[#1A1A1A] focus:border-transparent"
        />
        <button
          onClick={handleRegister}
          disabled={registering}
          className="px-3 py-1.5 text-xs text-[#1A1A1A] border border-[#E9ECEF] rounded-lg hover:bg-[#F1F3F5] transition-colors disabled:opacity-50"
        >
          {registering ? "注册中..." : "添加 Passkey"}
        </button>
      </div>
      {error && <p className="text-xs text-red-500 mt-2">{error}</p>}
    </div>
  )
}
