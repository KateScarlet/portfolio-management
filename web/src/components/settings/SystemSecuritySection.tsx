import * as api from "../../api"
import { WebAuthnDraft } from "./constants"

interface SystemSecuritySectionProps {
  oidcDraft: api.OIDCConfig
  onChangeOidc: (next: api.OIDCConfig) => void
  webauthnDraft: WebAuthnDraft
  onChangeWebAuthn: (next: WebAuthnDraft) => void
}

function WebAuthnConfigSection({
  draft,
  onChange,
}: {
  draft: WebAuthnDraft
  onChange: (d: WebAuthnDraft) => void
}) {
  return (
    <div>
      <div className="flex items-center justify-between mb-4">
        <div>
          <label className="block text-sm font-medium text-[#1A1A1A]">
            Passkey 登录 (WebAuthn)
          </label>
          <p className="text-xs text-[#6C757D] mt-1">配置 Passkey 无密码登录</p>
        </div>
        <button
          onClick={() => onChange({ ...draft, enabled: !draft.enabled })}
          className={`relative inline-flex h-6 w-11 items-center rounded-full transition-colors ${
            draft.enabled ? "bg-[#1A1A1A]" : "bg-[#E9ECEF]"
          }`}
        >
          <span
            className={`inline-block h-4 w-4 transform rounded-full bg-white transition-transform ${
              draft.enabled ? "translate-x-6" : "translate-x-1"
            }`}
          />
        </button>
      </div>

      {draft.enabled && (
        <div className="space-y-3">
          <div>
            <label className="block text-xs font-medium text-[#6C757D] mb-1">RPID (域名)</label>
            <input
              type="text"
              value={draft.rpid}
              onChange={(e) => onChange({ ...draft, rpid: e.target.value })}
              placeholder="localhost"
              className="w-full px-3 py-2 text-sm border border-[#E9ECEF] rounded-lg focus:outline-none focus:ring-2 focus:ring-[#1A1A1A] focus:border-transparent"
            />
          </div>

          <div>
            <label className="block text-xs font-medium text-[#6C757D] mb-1">
              RPOrigins (逗号分隔)
            </label>
            <input
              type="text"
              value={draft.rpOrigins}
              onChange={(e) => onChange({ ...draft, rpOrigins: e.target.value })}
              placeholder="http://localhost:3000"
              className="w-full px-3 py-2 text-sm border border-[#E9ECEF] rounded-lg focus:outline-none focus:ring-2 focus:ring-[#1A1A1A] focus:border-transparent"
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
    <div className="space-y-6">
      <div>
        <div className="flex items-center justify-between mb-4">
          <div>
            <label className="block text-sm font-medium text-[#1A1A1A]">SSO 登录 (OIDC)</label>
            <p className="text-xs text-[#6C757D] mt-1">配置 OpenID Connect 单点登录</p>
          </div>
          <button
            onClick={() => onChangeOidc({ ...oidcDraft, enabled: !oidcDraft.enabled })}
            className={`relative inline-flex h-6 w-11 items-center rounded-full transition-colors ${
              oidcDraft.enabled ? "bg-[#1A1A1A]" : "bg-[#E9ECEF]"
            }`}
          >
            <span
              className={`inline-block h-4 w-4 transform rounded-full bg-white transition-transform ${
                oidcDraft.enabled ? "translate-x-6" : "translate-x-1"
              }`}
            />
          </button>
        </div>

        {oidcDraft.enabled && (
          <div className="space-y-4">
            <div>
              <label className="block text-xs font-medium text-[#6C757D] mb-1">Issuer URL</label>
              <input
                type="text"
                value={oidcDraft.issuer}
                onChange={(e) => onChangeOidc({ ...oidcDraft, issuer: e.target.value })}
                placeholder="https://your-provider.example.com"
                className="w-full px-3 py-2 text-sm border border-[#E9ECEF] rounded-lg focus:outline-none focus:ring-2 focus:ring-[#1A1A1A] focus:border-transparent"
              />
            </div>

            <div>
              <label className="block text-xs font-medium text-[#6C757D] mb-1">Client ID</label>
              <input
                type="text"
                value={oidcDraft.clientID}
                onChange={(e) => onChangeOidc({ ...oidcDraft, clientID: e.target.value })}
                className="w-full px-3 py-2 text-sm border border-[#E9ECEF] rounded-lg focus:outline-none focus:ring-2 focus:ring-[#1A1A1A] focus:border-transparent"
              />
            </div>

            <div>
              <label className="block text-xs font-medium text-[#6C757D] mb-1">Client Secret</label>
              <input
                type="password"
                value={oidcDraft.clientSecret}
                onChange={(e) => onChangeOidc({ ...oidcDraft, clientSecret: e.target.value })}
                className="w-full px-3 py-2 text-sm border border-[#E9ECEF] rounded-lg focus:outline-none focus:ring-2 focus:ring-[#1A1A1A] focus:border-transparent"
              />
            </div>

            <div>
              <label className="block text-xs font-medium text-[#6C757D] mb-1">Redirect URL</label>
              <input
                type="text"
                value={oidcDraft.redirectURL}
                onChange={(e) => onChangeOidc({ ...oidcDraft, redirectURL: e.target.value })}
                placeholder="http://localhost:3000/api/auth/oidc/callback"
                className="w-full px-3 py-2 text-sm border border-[#E9ECEF] rounded-lg focus:outline-none focus:ring-2 focus:ring-[#1A1A1A] focus:border-transparent"
              />
            </div>
          </div>
        )}
      </div>

      <WebAuthnConfigSection draft={webauthnDraft} onChange={onChangeWebAuthn} />
    </div>
  )
}
