import { describe, expect, it } from 'vitest'
import { composeYAMLToSpec, parseByteSize, specToComposeYAML } from './composeSpecCodec'
import { ContainerSpec } from './containerHelpers'

describe('composeSpecCodec', () => {
  it('parses memory sizes accurately', () => {
    expect(parseByteSize('512m')).toBe(512 * 1024 * 1024)
    expect(parseByteSize('1.5g')).toBe(Math.round(1.5 * 1024 ** 3))
    expect(parseByteSize('256MiB')).toBe(256 * 1024 * 1024)
    expect(parseByteSize(1024)).toBe(1024)
    expect(parseByteSize('invalid')).toBe(0)
  })

  it('round-trips a full ContainerSpec through Compose YAML losslessly', () => {
    const orig: ContainerSpec = {
      name: 'freellmapi',
      image: 'ghcr.io/tashfeenahmed/freellmapi:latest',
      force_pull: true,
      ports: [
        { host_ip: '127.0.0.1', host_port: 13001, container_port: 3001, protocol: 'tcp' },
        { host_ip: '', host_port: 1900, container_port: 1900, protocol: 'udp' },
      ],
      networks: [
        { network: 'app-net', mac_address: '02:42:ac:11:00:02', ipv4: '172.20.0.10', ipv6: '' },
      ],
      mounts: [
        { type: 'bind', source: '/opt/freellmapi/data', target: '/app/data', read_only: false },
        { type: 'volume', source: 'cache-vol', target: '/cache', read_only: true },
      ],
      extra_hosts: [{ hostname: 'host.docker.internal', ip: '172.17.0.1' }],
      env: ['TZ=Asia/Shanghai', 'API_URL=https://api.example.com:8443/v1?a=1'],
      labels: { 'app.tier': 'api', 'maintainer': 'ops' },
      entrypoint: ['/sbin/tini', '--'],
      command: ['node', 'server.js'],
      working_dir: '/app',
      user: '1000:1000',
      open_stdin: true,
      tty: true,
      privileged: false,
      resources: {
        nano_cpus: 1.5 * 1e9,
        memory_bytes: 512 * 1024 * 1024,
        shm_size_bytes: 64 * 1024 * 1024,
      },
      restart_policy: { name: 'on-failure', maximum_retry_count: 3 },
      cap_add: ['NET_ADMIN'],
      devices: ['/dev/net/tun:/dev/net/tun'],
    }

    const yaml = specToComposeYAML(orig)
    expect(yaml).toContain('services:')
    expect(yaml).toContain('external: true')
    expect(yaml).toContain('127.0.0.1:13001:3001')

    const res = composeYAMLToSpec(yaml, { name: 'freellmapi' })
    expect(res.error).toBeUndefined()
    expect(res.extraServicesCount).toBe(0)
    const got = res.spec!
    expect(got.name).toBe(orig.name)
    expect(got.image).toBe(orig.image)
    expect(got.force_pull).toBe(true)
    expect(got.ports).toEqual(orig.ports)
    expect(got.networks).toEqual(orig.networks)
    expect(got.mounts).toEqual(orig.mounts)
    expect(got.extra_hosts).toEqual(orig.extra_hosts)
    expect(got.env).toEqual(orig.env)
    expect(got.labels).toEqual(orig.labels)
    expect(got.entrypoint).toEqual(orig.entrypoint)
    expect(got.command).toEqual(orig.command)
    expect(got.working_dir).toBe('/app')
    expect(got.user).toBe('1000:1000')
    expect(got.open_stdin).toBe(true)
    expect(got.tty).toBe(true)
    expect(got.resources?.nano_cpus).toBe(1.5 * 1e9)
    expect(got.resources?.memory_bytes).toBe(512 * 1024 * 1024)
    expect(got.resources?.shm_size_bytes).toBe(64 * 1024 * 1024)
    expect(got.restart_policy).toEqual({ name: 'on-failure', maximum_retry_count: 3 })
    expect(got.cap_add).toEqual(['NET_ADMIN'])
    expect(got.devices).toEqual(['/dev/net/tun:/dev/net/tun'])
  })

  it('parses third-party Compose YAML formats and multi-service warning', () => {
    const raw = `
services:
  web:
    image: nginx:1.27-alpine
    network_mode: host
    environment:
      NODE_ENV: production
      PORT: 3000
    labels:
      - env=prod
    ports:
      - target: 80
        published: 8080
        protocol: tcp
    volumes:
      - type: bind
        source: /srv/www
        target: /usr/share/nginx/html
        read_only: true
    deploy:
      resources:
        limits:
          cpus: "0.5"
          memory: 256M
  redis:
    image: redis:7-alpine
`
    const res = composeYAMLToSpec(raw)
    expect(res.error).toBeUndefined()
    expect(res.serviceName).toBe('web')
    expect(res.extraServicesCount).toBe(1)
    expect(res.spec?.networks?.[0].network).toBe('host')
    expect(res.spec?.env).toEqual(['NODE_ENV=production', 'PORT=3000'])
    expect(res.spec?.labels).toEqual({ env: 'prod' })
    expect(res.spec?.ports).toEqual([{ host_ip: '', host_port: 8080, container_port: 80, protocol: 'tcp' }])
    expect(res.spec?.mounts).toEqual([{ type: 'bind', source: '/srv/www', target: '/usr/share/nginx/html', read_only: true }])
    expect(res.spec?.resources?.nano_cpus).toBe(0.5 * 1e9)
    expect(res.spec?.resources?.memory_bytes).toBe(256 * 1024 * 1024)
  })

  it('reports invalid YAML and missing image cleanly', () => {
    expect(composeYAMLToSpec('').error).toBeTruthy()
    expect(composeYAMLToSpec('services:\n  a: [unclosed').error).toBeTruthy()
    expect(composeYAMLToSpec('services:\n  app:\n    restart: always\n').error).toContain('image')
  })
})
