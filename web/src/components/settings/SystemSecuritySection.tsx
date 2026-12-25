import * as api from "../../api"
import { cn } from "../../utils"
import { INPUT_CLASS, LABEL_CLASS } from "../ui/styles"
import { WebAuthnDraft } from "./constants"

interface SystemSecuritySectionProps {
  oidcDraft: api.OIDCConfig
  onChangeOidc: (next: api.OIDCConfig) => void
  webauthnDraft: WebAuthnDraft
  onChangeWebAuthn: (next: WebAuthnDraft) => void
}

function SecurityToggle({ checked, onToggle }: { checked: boolean; onToggle: () => void }) {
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

function WebAuthnConfigSection({
  draft,
  onChange,
}: {
  draft: WebAuthnDraft
  onChange: (d: WebAuthnDraft) => void
}) {
  return (
    <div className="rounded-xl border border-[#EEF0F4] bg-[#FAFBFD]/60 p-4">
      <div className="flex items-center justify-between gap-4">
        <div>
          <label className="block text-sm font-semibold text-[#14161A]">
            Passkey 登录 (WebAuthn)
          </label>
          <p className="mt-1 text-xs text-[#767E8F]">配置 Passkey 无密码登录</p>
        </div>
        <SecurityToggle
          checked={draft.enabled}
          onToggle={() => onChange({ ...draft, enabled: !draft.enabled })}
        />
      </div>

      {draft.enabled && (
        <div className="mt-4 space-y-3.5 border-t border-[#EEF0F4] pt-4">
          <div>
            <label className={cn(LABEL_CLASS, "mb-1.5")}>RPID (域名)</label>
            <input
              type="text"
              value={draft.rpid}
              onChange={(e) => onChange({ ...draft, rpid: e.target.value })}
              placeholder="localhost"
              className={INPUT_CLASS}
            />
          </div>

          <div>
            <label className={cn(LABEL_CLASS, "mb-1.5")}>RPOrigins (逗号分隔)</label>
            <input
              type="text"
              value={draft.rpOrigins}
              onChange={(e) => onChange({ ...draft, rpOrigins: e.target.value })}
              placeholder="http://localhost:3000"
              className={INPUT_CLASS}
            />
          </div>
        </div>
      )}
    </div>
  )
}

export default function SystemSecuritySection({
  oidcDraft,
  onChangeOidc,
  webauthnDraft,
  onChangeWebAuthn,
}: SystemSecuritySectionProps) {
  return (
    <div className="space-y-4">
      <div className="rounded-xl border border-[#EEF0F4] bg-[#FAFBFD]/60 p-4">
        <div className="flex items-center justify-between gap-4">
          <div>
            <label className="block text-sm font-semibold text-[#14161A]">SSO 登录 (OIDC)</label>
            <p className="mt-1 text-xs text-[#767E8F]">配置 OpenID Connect 单点登录</p>
          </div>
          <SecurityToggle
            checked={oidcDraft.enabled}
            onToggle={() => onChangeOidc({ ...oidcDraft, enabled: !oidcDraft.enabled })}
          />
        </div>

        {oidcDraft.enabled && (
          <div className="mt-4 space-y-3.5 border-t border-[#EEF0F4] pt-4">
            <div>
              <label className={cn(LABEL_CLASS, "mb-1.5")}>Issuer URL</label>
              <input
                type="text"
                value={oidcDraft.issuer}
                onChange={(e) => onChangeOidc({ ...oidcDraft, issuer: e.target.value })}
                placeholder="https://your-provider.example.com"
                className={INPUT_CLASS}
              />
            </div>

            <div>
              <label className={cn(LABEL_CLASS, "mb-1.5")}>Client ID</label>
              <input
                type="text"
                value={oidcDraft.clientID}
                onChange={(e) => onChangeOidc({ ...oidcDraft, clientID: e.target.value })}
                className={INPUT_CLASS}
              />
            </div>

            <div>
              <label className={cn(LABEL_CLASS, "mb-1.5")}>Client Secret</label>
              <input
                type="password"
                value={oidcDraft.clientSecret}
                onChange={(e) => onChangeOidc({ ...oidcDraft, clientSecret: e.target.value })}
                placeholder={oidcDraft.hasClientSecret ? "已配置（留空保持不变）" : ""}
                className={INPUT_CLASS}
              />
            </div>

            <div>
              <label className={cn(LABEL_CLASS, "mb-1.5")}>Redirect URL</label>
              <input
                type="text"
                value={oidcDraft.redirectURL}
                onChange={(e) => onChangeOidc({ ...oidcDraft, redirectURL: e.target.value })}
                placeholder="http://localhost:3000/api/auth/oidc/callback"
                className={INPUT_CLASS}
              />
            </div>
          </div>
        )}
      </div>

      <WebAuthnConfigSection draft={webauthnDraft} onChange={onChangeWebAuthn} />
    </div>
  )
}
