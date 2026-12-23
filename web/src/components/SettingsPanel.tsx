import { useState, useRef, useCallback, useId } from "react"
import { Settings as SettingsIcon } from "lucide-react"
import { Settings, MarketSourceConfig, SnapshotStatus } from "../types"
import * as api from "../api"
import { cn } from "../utils"
import { useToast } from "./toast-context"
import { Modal, ModalFooter, ModalHeader } from "./ui/Modal"
import { BTN_GHOST, BTN_ICON, BTN_PRIMARY } from "./ui/styles"
import {
  PORTFOLIO_SECTIONS,
  SYSTEM_SECTIONS,
  SettingsScope,
  USER_SECTIONS,
  WebAuthnDraft,
} from "./settings/constants"
import InvestSection from "./settings/InvestSection"
import { DisplaySection, SyncSection } from "./settings/SyncDisplaySections"
import SnapshotSection from "./settings/SnapshotSection"
import NotifySection from "./settings/NotifySection"
import PortfolioDataSection from "./settings/PortfolioDataSection"
import BackupRestoreSection from "./settings/BackupRestoreSection"
import MarketSourcesSection from "./settings/MarketSourcesSection"
import PasskeyManager from "./settings/PasskeyManager"
import SystemSecuritySection from "./settings/SystemSecuritySection"

interface SettingsPanelProps {
  settings: Settings
  onSave: (settings: Settings) => void | Promise<void>
  userRole: "admin" | "user"
  portfolioId: string
  onDataChanged?: () => void | Promise<void>
}

export default function SettingsPanel({
  settings,
  onSave,
  userRole,
  portfolioId,
  onDataChanged,
}: SettingsPanelProps) {
  const { showToast } = useToast()
  const titleId = useId()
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
  const [snapshotStatus, setSnapshotStatus] = useState<SnapshotStatus | null>(null)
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
    setSnapshotStatus(null)
    webauthnLoadedRef.current = false
    marketSourcesLoadedRef.current = false
    setMarketSources(null)
    setIsOpen(true)
    api
      .fetchSnapshotStatus(portfolioId)
      .then((st) => setSnapshotStatus(st))
      .catch(() => setSnapshotStatus(null))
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
        className={BTN_ICON}
        title="设置"
        aria-label="设置"
      >
        <SettingsIcon className="h-4 w-4" />
      </button>

      {isOpen && (
        <Modal
          onClose={() => setIsOpen(false)}
          closeDisabled={saving}
          titleId={titleId}
          maxWidthClass="max-w-2xl"
          backdropAlign="responsive"
          panelClassName="sm:max-h-[82vh]"
        >
          <ModalHeader
            title="设置"
            subtitle="管理组合策略、显示偏好、通知与安全配置"
            titleId={titleId}
            icon={<SettingsIcon className="h-5 w-5" />}
            onClose={() => setIsOpen(false)}
            closeDisabled={saving}
          />

          <div className="shrink-0 border-b border-[#EEF0F4] bg-white px-4 py-2.5 sm:px-6 sm:py-3">
            <div className="flex gap-1 rounded-xl bg-[#EFF1F5] p-1" role="tablist">
              <button
                type="button"
                role="tab"
                aria-selected={activeScope === "portfolio"}
                onClick={() => handleScopeChange("portfolio")}
                className={cn(
                  "flex-1 rounded-lg px-3 py-1.5 text-sm font-medium transition-all",
                  activeScope === "portfolio"
                    ? "bg-white text-[#14161A] shadow-[0_1px_2px_rgba(15,23,42,0.06)]"
                    : "text-[#5A6272] hover:text-[#14161A]"
                )}
              >
                组合设置
              </button>
              <button
                type="button"
                role="tab"
                aria-selected={activeScope === "user"}
                onClick={() => handleScopeChange("user")}
                className={cn(
                  "flex-1 rounded-lg px-3 py-1.5 text-sm font-medium transition-all",
                  activeScope === "user"
                    ? "bg-white text-[#14161A] shadow-[0_1px_2px_rgba(15,23,42,0.06)]"
                    : "text-[#5A6272] hover:text-[#14161A]"
                )}
              >
                用户设置
              </button>
              {userRole === "admin" && (
                <button
                  type="button"
                  role="tab"
                  aria-selected={activeScope === "system"}
                  onClick={() => handleScopeChange("system")}
                  className={cn(
                    "flex-1 rounded-lg px-3 py-1.5 text-sm font-medium transition-all",
                    activeScope === "system"
                      ? "bg-white text-[#14161A] shadow-[0_1px_2px_rgba(15,23,42,0.06)]"
                      : "text-[#5A6272] hover:text-[#14161A]"
                  )}
                >
                  系统设置
                </button>
              )}
            </div>
          </div>

          {/* Body: horizontal pills on mobile, sidebar on desktop */}
          <div className="flex min-h-0 flex-1 flex-col sm:flex-row">
            {/* Sidebar / Mobile nav */}
            <nav className="no-scrollbar flex shrink-0 gap-1.5 overflow-x-auto border-b border-[#EEF0F4] bg-[#FAFBFD] px-4 py-2.5 sm:block sm:w-40 sm:overflow-y-auto sm:border-b-0 sm:border-r sm:px-2.5 sm:py-3">
              {visibleSections.map((s) => {
                const Icon = s.icon
                return (
                  <button
                    key={s.id}
                    type="button"
                    onClick={() => setActiveSection(s.id)}
                    className={cn(
                      "flex shrink-0 items-center gap-1.5 whitespace-nowrap rounded-xl px-3 py-1.5 text-xs font-medium transition-all sm:mb-1 sm:w-full sm:gap-2 sm:py-2 sm:text-sm",
                      activeSection === s.id
                        ? "bg-[#14161A] text-white shadow-[0_1px_2px_rgba(15,23,42,0.12)]"
                        : "text-[#5A6272] hover:bg-[#EFF1F5] hover:text-[#14161A]"
                    )}
                  >
                    <Icon className="h-4 w-4 shrink-0" />
                    {s.label}
                  </button>
                )
              })}
            </nav>

            {/* Content */}
            <div className="scrollbar-thin flex-1 overflow-y-auto px-4 py-4 sm:px-6">
              {activeSection === "invest" && <InvestSection draft={draft} onChange={patchDraft} />}
              {activeSection === "sync" && <SyncSection draft={draft} onChange={patchDraft} />}
              {activeSection === "snapshot" && (
                <SnapshotSection
                  draft={draft}
                  savedSettings={settings}
                  onChange={patchDraft}
                  status={snapshotStatus}
                />
              )}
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
              {activeSection === "portfolio-data" && (
                <PortfolioDataSection portfolioId={portfolioId} onImported={onDataChanged} />
              )}
              {activeSection === "backup" && (
                <BackupRestoreSection
                  onRestored={async () => {
                    await onDataChanged?.()
                    setIsOpen(false)
                  }}
                />
              )}
              {activeSection === "security" && (
                <div className="space-y-4">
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

          <ModalFooter className="gap-2.5 sm:gap-2.5">
            <button
              type="button"
              onClick={() => setIsOpen(false)}
              disabled={saving}
              className={cn(BTN_GHOST, "flex-1 sm:flex-none")}
            >
              取消
            </button>
            <button
              type="button"
              onClick={handleSave}
              disabled={saving}
              className={cn(BTN_PRIMARY, "flex-[1.5] sm:flex-none")}
            >
              {saving ? "保存中..." : "保存"}
            </button>
          </ModalFooter>
        </Modal>
      )}
    </>
  )
}
