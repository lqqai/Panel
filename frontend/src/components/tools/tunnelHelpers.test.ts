import { describe, expect, it } from 'vitest'
import {
  buildHy2ShareURI,
  buildTsubasaShareURI,
  buildYamabikoClientConfig,
  ensureClientConfigPassword,
  extractHy2Password,
  extractTsubasaPassword,
  extractTunnelFirewallRule,
} from './tunnelHelpers'

describe('tunnelHelpers', () => {
  it('fills empty passwords without overwriting existing ones', () => {
    const tFilled = ensureClientConfigPassword('tsubasa', 'listen = ":15300"\npassword = ""\n')
    const tPass = extractTsubasaPassword(tFilled)
    expect(tPass.length).toBe(24)
    expect(extractTsubasaPassword(ensureClientConfigPassword('tsubasa', tFilled))).toBe(tPass)

    const hFilled = ensureClientConfigPassword('hysteria2', 'listen: :8443\nauth:\n  type: password\n  password: ""\n')
    const hPass = extractHy2Password(hFilled)
    expect(hPass.length).toBe(24)
    expect(extractHy2Password(ensureClientConfigPassword('hysteria2', hFilled))).toBe(hPass)
  })

  it('builds tsubasa:// share URI for tls obfs, quic look, port range, and IPv6', () => {
    const tlsCfg = 'listen = ":15300-15307"\nobfs = true\nobfs-prefix = "tls"\npassword = "p@ss word"\n'
    const res = buildTsubasaShareURI(tlsCfg, '2001:db8::1', 'Node-A')
    expect(res.error).toBeUndefined()
    expect(res.uri).toBe('tsubasa://p%40ss%20word@[2001:db8::1]:15300?obfs=tls#Node-A')

    const quicCfg = 'listen = ":443"\nobfs = false\nlook = "quic"\nlook-site = "www.bing.com:443"\npassword = "secret"\n'
    const qRes = buildTsubasaShareURI(quicCfg, '1.2.3.4', 'QUIC')
    expect(qRes.uri).toBe('tsubasa://secret@1.2.3.4:443?look=quic&sni=www.bing.com#QUIC')

    expect(buildTsubasaShareURI('listen = ":15300"\npassword = ""\n', '1.2.3.4').error).toBeTruthy()
  })

  it('builds yamabiko.toml client config', () => {
    const res = buildYamabikoClientConfig('listen = ":15300"\nfec = true\nobfs = true\npassword = "abc"\n', '1.2.3.4', 'HK')
    expect(res.error).toBeUndefined()
    expect(res.text).toContain('tsubasa://abc@1.2.3.4:15300?obfs=tls#HK')
    expect(res.text).toContain('tun-addr = "10.9.0.2/24"')
    expect(res.text).toContain('[fec]')
  })

  it('builds hysteria2:// share URI for self-signed, ACME, and Salamander obfs', () => {
    const selfCfg = 'listen: :8443\ntls:\n  cert: /a/server.crt\n  key: /a/server.key\nauth:\n  type: password\n  password: "pw+1"\n'
    const r1 = buildHy2ShareURI(selfCfg, '5.6.7.8', 'Hy2-DE')
    expect(r1.uri).toBe('hysteria2://pw%2B1@5.6.7.8:8443/?sni=bing.com&insecure=1#Hy2-DE')

    const acmeCfg = [
      'listen: :443',
      'acme:',
      '  domains:',
      '    - hy.example.com',
      '  email: a@example.com',
      'auth:',
      '  type: password',
      '  password: "strong"',
      'obfs:',
      '  type: salamander',
      '  salamander:',
      '    password: "obf"',
    ].join('\n')
    const r2 = buildHy2ShareURI(acmeCfg, '5.6.7.8', 'Hy2-ACME')
    expect(r2.uri).toBe('hysteria2://strong@hy.example.com:443/?obfs=salamander&obfs-password=obf#Hy2-ACME')
  })

  it('extracts firewall port/proto rules for tsubasa, hysteria2, and frps', () => {
    expect(extractTunnelFirewallRule('tsubasa', 'listen = ":15300-15307"\n')).toEqual({
      port: '15300-15307',
      proto: 'udp',
      note: 'Tsubasa',
    })
    expect(extractTunnelFirewallRule('tsubasa', 'listen = "[::]:443"\n')).toEqual({
      port: '443',
      proto: 'udp',
      note: 'Tsubasa',
    })
    expect(extractTunnelFirewallRule('hysteria2', 'listen: :8443\n')).toEqual({
      port: '8443',
      proto: 'udp',
      note: 'Hysteria 2',
    })
    expect(extractTunnelFirewallRule('frps', 'bindPort = 7000\n')).toEqual({
      port: '7000',
      proto: 'tcp',
      note: 'frps',
    })
    expect(extractTunnelFirewallRule('cloudflared', 'TUNNEL_TOKEN=abc')).toBeNull()
  })
})
