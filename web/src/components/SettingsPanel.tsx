import { useState, useRef, useCallback } from "react"
import { Settings as SettingsIcon } from "lucide-react"
import { Settings, MarketSourceConfig } from "../types"
import * as api from "../api"
import { useToast } from "./toast-context"
import {
  PORTFOLIO_SECTIONS,
  SYSTEM_SECTIONS,
  SettingsScope,
  USER_SECTIONS,
  WebAuthnDraft,
} from "./settings/constants"
import InvestSection from "./settings/InvestSection"
import { DisplaySection, SyncSection } from "./settings/SyncDisplaySections"
import NotifySection from "./settings/NotifySection"
import MarketSourcesSection from "./settings/MarketSourcesSection"
import PasskeyManager from "./settings/PasskeyManager"
import SystemSecuritySection from "./settings/SystemSecuritySection"

interface SettingsPanelProps {
  settings: Settings
  onSave: (settings: Settings) => void | Promise<void>
  userRole: "admin" | "user"
  portfolioId: string
}

export default function SettingsPanel({
  settings,
  onSave,
  userRole,
  portfolioId,
}: SettingsPanelProps) {
  const { showToast } = useToast()
  const [isOpen, setIsOpen] = useState(false)
  const [activeScope, setActiveScope] = useState<SettingsScope>("portfolio")
  const [activeSection, setActiveSection] = useState("invest")
  const [draft, setDraft] = useState(settings)
  const [saving, setSaving] = useState(false)
  const [oidcConfig, setOidcConfig] = useState<api.OIDCConfig | null>(null)
  const [oidcDraft, setOidcDraft] = useState<api.OIDCConfig>({
    enabled: false,
    issuer: "",
    clientID: "",
    clientSecret: "",
    redirectURL: "",
  })
  const [webauthnDraft, setWebauthnDraftState] = useState<WebAuthnDraft>({
    enabled: false,
    rpid: "",
    rpOrigins: "",
  })
  const webauthnLoadedRef = useRef(false)
  const webauthnDraftRef = useRef(webauthnDraft)
  const setWebauthnDraft = useCallback((next: WebAuthnDraft) => {
    webauthnDraftRef.current = next
    setWebauthnDraftState(next)
  }, [])

  const [marketSources, setMarketSources] = useState<MarketSourceConfig | null>(null)
  const [marketSourceDraft, setMarketSourceDraftState] = useState<Record<string, string[]>>({})
  const marketSourcesLoadedRef = useRef(false)
  const marketSourceDraftRef = useRef(marketSourceDraft)
  const setMarketSourceDraft = useCallback((next: Record<string, string[]>) => {
    marketSourceDraftRef.current = next
    setMarketSourceDraftState(next)
  }, [])

  const patchDraft = useCallback((patch: Partial<Settings>) => {
    setDraft((prev) => ({ ...prev, ...patch }))
  }, [])

  const handleOpen = () => {
    setDraft(settings)
    setActiveScope("portfolio")
    setActiveSection("invest")
    setOidcConfig(null)
    webauthnLoadedRef.current = false
    marketSourcesLoadedRef.current = false
    setMarketSources(null)
    setIsOpen(true)
    if (userRole === "admin") {
      api
        .fetchOIDCConfig()
        .then((config) => {
          setOidcConfig(config)
          setOidcDraft(config)
        })
        .catch(() => {})
      api
        .fetchWebAuthnConfig()
        .then((config) => {
          webauthnLoadedRef.current = true
          setWebauthnDraft({
            enabled: Boolean(config.enabled),
            rpid: config.rpid || "",
            rpOrigins: (config.rpOrigins ?? []).join(", "),
          })
        })
        .catch(() => {})
    }
    api
      .fetchMarketSources()
      .then((ms) => {
        marketSourcesLoadedRef.current = true
        setMarketSources(ms)
        setMarketSourceDraft(ms.config ?? {})
      })
      .catch(() => {})
  }

  const handleSave = async () => {
    setSaving(true)
    try {
      await onSave(draft)
      if (userRole === "admin") {
        if (oidcConfig) {
          const result = await api.updateOIDCConfig(oidcDraft)
          setOidcConfig(result)
          setOidcDraft(result)
        }
        if (webauthnLoadedRef.current) {
          const currentWebAuthn = webauthnDraftRef.current
          const origins = currentWebAuthn.rpOrigins
            .split(",")
            .map((s) => s.trim())
            .filter(Boolean)
          await api.updateWebAuthnConfig({
            enabled: currentWebAuthn.enabled,
            rpid: currentWebAuthn.rpid,
            rpOrigins: origins,
          })
        }
      }
      if (marketSourcesLoadedRef.current) {
        await api.updateMarketSources(marketSourceDraftRef.current)
      }
      setIsOpen(false)
      showToast("设置保存成功", "success")
    } catch (e) {
      console.error("Failed to save settings", e)
      showToast(e instanceof Error ? `设置保存失败：${e.message}` : "设置保存失败", "error")
    } finally {
      setSaving(false)
    }
  }

  const visibleSections =
    activeScope === "portfolio"
      ? PORTFOLIO_SECTIONS
      : activeScope === "user"
        ? USER_SECTIONS
        : SYSTEM_SECTIONS

  const handleScopeChange = (scope: SettingsScope) => {
    setActiveScope(scope)
    setActiveSection(
      scope === "portfolio" ? "invest" : scope === "user" ? "sources" : "system-security"
    )
  }

  return (
    <>
      <button
        type="button"
        onClick={handleOpen}
        className="flex h-8 w-8 items-center justify-center rounded-lg text-[#6C757D] transition-colors hover:bg-[#F1F3F5] hover:text-[#1A1A1A]"
        title="设置"
        aria-label="设置"
      >
        <SettingsIcon className="h-4 w-4" />
      </button>

      {isOpen && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/20"
          onClick={() => setIsOpen(false)}
        >
          <div
            className="bg-white rounded-2xl shadow-xl w-full max-w-2xl mx-4 max-h-[80vh] flex flex-col"
            onClick={(e) => e.stopPropagation()}
          >
            {/* Fixed Header */}
            <div className="flex items-center justify-between px-6 pt-6 pb-4">
              <h3 className="text-lg font-medium text-[#1A1A1A]">设置</h3>
              <button
                onClick={() => setIsOpen(false)}
                className="text-[#ADB5BD] hover:text-[#1A1A1A] text-xl leading-none"
              >
                &times;
              </button>
            </div>

            <div className="flex gap-1 mx-6 mb-4 p-1 rounded-lg bg-[#F1F3F5]" role="tablist">
              <button
                role="tab"
                aria-selected={activeScope === "portfolio"}
                onClick={() => handleScopeChange("portfolio")}
                className={`flex-1 px-3 py-1.5 text-sm rounded-md transition-colors ${
                  activeScope === "portfolio"
                    ? "bg-white text-[#1A1A1A] shadow-sm"
                    : "text-[#6C757D] hover:text-[#1A1A1A]"
                }`}
              >
                组合设置
              </button>
              <button
                role="tab"
                aria-selected={activeScope === "user"}
                onClick={() => handleScopeChange("user")}
                className={`flex-1 px-3 py-1.5 text-sm rounded-md transition-colors ${
                  activeScope === "user"
                    ? "bg-white text-[#1A1A1A] shadow-sm"
                    : "text-[#6C757D] hover:text-[#1A1A1A]"
                }`}
              >
                用户设置
              </button>
              {userRole === "admin" && (
                <button
                  role="tab"
                  aria-selected={activeScope === "system"}
                  onClick={() => handleScopeChange("system")}
                  className={`flex-1 px-3 py-1.5 text-sm rounded-md transition-colors ${
                    activeScope === "system"
                      ? "bg-white text-[#1A1A1A] shadow-sm"
                      : "text-[#6C757D] hover:text-[#1A1A1A]"
                  }`}
                >
                  系统设置
                </button>
              )}
            </div>

            {/* Body: sidebar + content */}
            <div className="flex flex-1 min-h-0">
              {/* Sidebar */}
              <nav className="w-36 shrink-0 border-r border-[#E9ECEF] px-2 pt-1 pb-4 overflow-y-auto">
                {visibleSections.map((s) => {
                  const Icon = s.icon
                  return (
                    <button
                      key={s.id}
                      onClick={() => setActiveSection(s.id)}
                      className={`w-full flex items-center gap-2 px-3 py-2 text-sm rounded-lg transition-colors mb-0.5 ${
                        activeSection === s.id
                          ? "bg-[#1A1A1A] text-white"
                          : "text-[#6C757D] hover:text-[#1A1A1A] hover:bg-[#F1F3F5]"
                      }`}
                    >
                      <Icon className="w-4 h-4 shrink-0" />
                      {s.label}
                    </button>
                  )
                })}
              </nav>

              {/* Content */}
              <div className="flex-1 overflow-y-auto scrollbar-thin px-6 pb-2 pt-1">
                {activeSection === "invest" && (
                  <InvestSection draft={draft} onChange={patchDraft} />
                )}
                {activeSection === "sync" && <SyncSection draft={draft} onChange={patchDraft} />}
                {activeSection === "sources" && (
                  <MarketSourcesSection
                    marketSources={marketSources}
                    marketSourceDraft={marketSourceDraft}
                    onChangeDraft={setMarketSourceDraft}
                  />
                )}
                {activeSection === "display" && (
                  <DisplaySection draft={draft} onChange={patchDraft} />
                )}
                {activeSection === "notify" && (
                  <NotifySection draft={draft} onChange={patchDraft} portfolioId={portfolioId} />
                )}
                {activeSection === "security" && (
                  <div className="space-y-6">
                    <PasskeyManager />
                  </div>
                )}
                {activeSection === "system-security" && userRole === "admin" && (
                  <SystemSecuritySection
                    oidcDraft={oidcDraft}
                    onChangeOidc={setOidcDraft}
                    webauthnDraft={webauthnDraft}
                    onChangeWebAuthn={setWebauthnDraft}
                  />
                )}
              </div>
            </div>

            {/* Fixed Footer */}
            <div className="flex justify-end gap-3 px-6 py-4 border-t border-[#E9ECEF]">
              <button
                onClick={() => setIsOpen(false)}
                className="px-4 py-2 text-sm text-[#6C757D] hover:text-[#1A1A1A] transition-colors"
              >
                取消
              </button>
              <button
                onClick={handleSave}
                disabled={saving}
                className="px-4 py-2 text-sm bg-[#1A1A1A] text-white rounded-lg hover:bg-[#333] transition-colors disabled:opacity-60 disabled:cursor-not-allowed"
              >
                {saving ? "保存中..." : "保存"}
              </button>
            </div>
          </div>
        </div>
      )}
    </>
  )
}
