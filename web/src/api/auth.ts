import type {
  PublicKeyCredentialCreationOptionsJSON,
  PublicKeyCredentialRequestOptionsJSON,
  RegistrationResponseJSON,
  AuthenticationResponseJSON,
} from "@simplewebauthn/browser"
import type { UserInfo } from "../types"
import { request } from "./client"

export async function fetchSetupStatus(): Promise<{ configured: boolean }> {
  return request<{ configured: boolean }>("/api/setup/status")
}

export async function submitSetup(config: {
  databaseType: string
  databaseHost: string
  databasePort: string
  databaseName: string
  databaseUsername: string
  databasePassword: string
  databaseSslMode: string
  username: string
  password: string
}): Promise<{ success: boolean }> {
  return request<{ success: boolean }>("/api/setup/complete", {
    method: "POST",
    body: JSON.stringify(config),
  })
}

export async function login(username: string, password: string): Promise<{ user: UserInfo }> {
  return request<{ user: UserInfo }>("/api/auth/login", {
    method: "POST",
    body: JSON.stringify({ username, password }),
  })
}

export async function logout(): Promise<void> {
  await request<{ success: boolean }>("/api/auth/logout", { method: "POST" })
}

export async function fetchMe(): Promise<UserInfo> {
  return request<UserInfo>("/api/auth/me")
}

export async function register(
  username: string,
  password: string,
  role: string
): Promise<UserInfo> {
  return request<UserInfo>("/api/users", {
    method: "POST",
    body: JSON.stringify({ username, password, role }),
  })
}

export async function listUsers(): Promise<UserInfo[]> {
  return request<UserInfo[]>("/api/users")
}

export async function deleteUser(id: string): Promise<void> {
  await request<{ success: boolean }>(`/api/users/${id}`, { method: "DELETE" })
}

export interface OIDCConfig {
  enabled: boolean
  issuer: string
  clientID: string
  clientSecret: string
  hasClientSecret?: boolean
  redirectURL: string
}

export async function fetchOIDCConfig(): Promise<OIDCConfig> {
  return request<OIDCConfig>("/api/oidc/config")
}

export async function updateOIDCConfig(config: OIDCConfig): Promise<OIDCConfig> {
  return request<OIDCConfig>("/api/oidc/config", {
    method: "PUT",
    body: JSON.stringify(config),
  })
}

export interface WebAuthnConfig {
  enabled: boolean
  rpid: string
  rpOrigins: string[]
}

export async function fetchWebAuthnConfig(): Promise<WebAuthnConfig> {
  return request<WebAuthnConfig>("/api/oidc/webauthn-config")
}

export async function updateWebAuthnConfig(config: WebAuthnConfig): Promise<WebAuthnConfig> {
  return request<WebAuthnConfig>("/api/oidc/webauthn-config", {
    method: "PUT",
    body: JSON.stringify(config),
  })
}

export interface WebAuthnCredentialInfo {
  id: string
  name: string
  createdAt: string | number
  lastUsedAt: string | number | null
}

export async function webAuthnRegisterStart(
  name: string
): Promise<PublicKeyCredentialCreationOptionsJSON> {
  return request("/api/webauthn/register/start", {
    method: "POST",
    body: JSON.stringify({ name }),
  })
}

export async function webAuthnRegisterFinish(
  data: RegistrationResponseJSON
): Promise<{ success: string }> {
  return request("/api/webauthn/register/finish", {
    method: "POST",
    body: JSON.stringify(data),
  })
}

export async function webAuthnLoginStart(): Promise<PublicKeyCredentialRequestOptionsJSON> {
  return request("/api/webauthn/login/start", { method: "POST" })
}

export async function webAuthnLoginFinish(
  data: AuthenticationResponseJSON
): Promise<{ user: UserInfo }> {
  return request<{ user: UserInfo }>("/api/webauthn/login/finish", {
    method: "POST",
    body: JSON.stringify(data),
  })
}

export async function webAuthnListCredentials(): Promise<WebAuthnCredentialInfo[]> {
  return request<WebAuthnCredentialInfo[]>("/api/webauthn/credentials")
}

export async function webAuthnDeleteCredential(id: string): Promise<void> {
  await request<{ success: boolean }>(`/api/webauthn/credentials/${id}`, { method: "DELETE" })
}
