import { describe, expect, it } from 'vitest'
import {
  buildAppAccessURL,
  extractProxyPortLabel,
  guessAppSlug,
  parsePrimaryHostPort,
  splitDomainHostRecord,
} from './simpleHelpers'

describe('simpleHelpers', () => {
  it('guesses bundled app icon slugs from container name or image', () => {
    expect(guessAppSlug('my-blog', 'halohub/halo:2.20')).toBe('halo')
    expect(guessAppSlug('db-main', 'mariadb:11')).toBe('mysql')
    expect(guessAppSlug('bitwarden', 'vaultwarden/server:latest')).toBe('vaultwarden')
    expect(guessAppSlug('unknown-app', 'custom/service:1')).toBeUndefined()
  })

  it('extracts primary TCP web host port ignoring UDP-only mappings', () => {
    expect(parsePrimaryHostPort('7359/udp, 8096:8096/tcp, 1900/udp')).toBe(8096)
    expect(parsePrimaryHostPort('0.0.0.0:13001->3001/tcp, [::]:13001->3001/tcp')).toBe(13001)
    expect(parsePrimaryHostPort('0.0.0.0:9999->9999/tcp, 0.0.0.0:8080->80/tcp')).toBe(8080)
    expect(parsePrimaryHostPort('51820/udp')).toBeNull()
  })

  it('builds clickable access URLs and parses DNS host records', () => {
    expect(buildAppAccessURL('1.2.3.4', 8096)).toBe('http://1.2.3.4:8096')
    expect(buildAppAccessURL('1.2.3.4', 443)).toBe('https://1.2.3.4')
    expect(buildAppAccessURL('1.2.3.4', 80)).toBe('http://1.2.3.4')
    expect(buildAppAccessURL('2001:db8::1', 5244)).toBe('http://[2001:db8::1]:5244')
    expect(buildAppAccessURL('', 8096)).toBeNull()
    expect(extractProxyPortLabel('http://127.0.0.1:8096')).toBe(':8096')
    expect(splitDomainHostRecord('blog.example.com')).toBe('blog')
    expect(splitDomainHostRecord('example.com')).toBe('@')
  })
})
