import { api } from './api'
import { setActiveProfileToken } from './serverProfiles'

function b64uToBuf(b64u: string): ArrayBuffer {
  const pad = '='.repeat((4 - (b64u.length % 4)) % 4)
  const raw = atob((b64u + pad).replace(/-/g, '+').replace(/_/g, '/'))
  const bytes = new Uint8Array(raw.length)
  for (let i = 0; i < raw.length; i++) bytes[i] = raw.charCodeAt(i)
  return bytes.buffer
}

function bufToB64u(buf: ArrayBuffer): string {
  const bytes = new Uint8Array(buf)
  let s = ''
  for (let i = 0; i < bytes.length; i++) s += String.fromCharCode(bytes[i])
  return btoa(s).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/g, '')
}

export function isPasskeySupported(): boolean {
  return (
    typeof window !== 'undefined' &&
    window.isSecureContext &&
    typeof window.PublicKeyCredential !== 'undefined' &&
    typeof navigator.credentials?.create === 'function'
  )
}

export async function registerPasskey(name: string): Promise<void> {
  if (!isPasskeySupported()) throw new Error('当前环境不支持 Passkey / WebAuthn（需 HTTPS）')
  const opts = await api<{
    challenge: string
    rp: PublicKeyCredentialRpEntity
    user: { id: string; name: string; displayName: string }
    pubKeyCredParams: PublicKeyCredentialParameters[]
    timeout?: number
    attestation?: AttestationConveyancePreference
    excludeCredentials?: { type: 'public-key'; id: string }[]
    authenticatorSelection?: AuthenticatorSelectionCriteria
  }>('/api/v1/auth/passkeys/register/begin', { method: 'POST', nodeId: 'local' })

  const cred = (await navigator.credentials.create({
    publicKey: {
      challenge: b64uToBuf(opts.challenge),
      rp: opts.rp,
      user: {
        id: b64uToBuf(opts.user.id),
        name: opts.user.name,
        displayName: opts.user.displayName,
      },
      pubKeyCredParams: opts.pubKeyCredParams,
      timeout: opts.timeout || 60000,
      attestation: opts.attestation || 'none',
      excludeCredentials: (opts.excludeCredentials || []).map((c) => ({
        type: 'public-key',
        id: b64uToBuf(c.id),
      })),
      authenticatorSelection: opts.authenticatorSelection,
    },
  })) as PublicKeyCredential | null

  if (!cred) throw new Error('Passkey 注册已取消')
  const resp = cred.response as AuthenticatorAttestationResponse
  await api('/api/v1/auth/passkeys/register/finish', {
    method: 'POST',
    nodeId: 'local',
    body: JSON.stringify({
      name: name.trim(),
      clientDataJSON: bufToB64u(resp.clientDataJSON),
      attestationObject: bufToB64u(resp.attestationObject),
      transports: typeof resp.getTransports === 'function' ? resp.getTransports() : [],
    }),
  })
}

export async function loginWithPasskey(username?: string): Promise<void> {
  if (!isPasskeySupported()) throw new Error('当前环境不支持 Passkey / WebAuthn（需 HTTPS）')
  const opts = await api<{
    challenge: string
    rpId: string
    timeout?: number
    userVerification?: UserVerificationRequirement
    allowCredentials?: { type: 'public-key'; id: string }[]
  }>('/api/v1/auth/passkeys/login/begin', {
    method: 'POST',
    nodeId: 'local',
    body: JSON.stringify({ username: username?.trim() || '' }),
  })

  const assertion = (await navigator.credentials.get({
    publicKey: {
      challenge: b64uToBuf(opts.challenge),
      rpId: opts.rpId,
      timeout: opts.timeout || 60000,
      userVerification: opts.userVerification || 'preferred',
      allowCredentials: (opts.allowCredentials || []).map((c) => ({
        type: 'public-key',
        id: b64uToBuf(c.id),
      })),
    },
  })) as PublicKeyCredential | null

  if (!assertion) throw new Error('Passkey 验证已取消')
  const resp = assertion.response as AuthenticatorAssertionResponse
  const res = await api<{ session_token?: string }>('/api/v1/auth/passkeys/login/finish', {
    method: 'POST',
    nodeId: 'local',
    body: JSON.stringify({
      id: bufToB64u(assertion.rawId),
      clientDataJSON: bufToB64u(resp.clientDataJSON),
      authenticatorData: bufToB64u(resp.authenticatorData),
      signature: bufToB64u(resp.signature),
    }),
  })
  if (res?.session_token) {
    setActiveProfileToken(res.session_token)
  }
}
