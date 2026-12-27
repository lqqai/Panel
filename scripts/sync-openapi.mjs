#!/usr/bin/env node
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(__dirname, '..')
const API_DIR = path.join(ROOT, 'internal', 'server', 'api')
const OPENAPI_PATH = path.join(ROOT, 'docs', 'openapi.yaml')

// Collect all registered REST routes from internal/server/api/*.go
const routeMap = new Map() // path -> Set(method)
const reReg = /(?:reg|mux\.HandleFunc)\("(GET|POST|PUT|DELETE|PATCH)\s+(\/api\/v1\/[^"]+)"/g

for (const file of fs.readdirSync(API_DIR)) {
  if (!file.endsWith('.go') || file.endsWith('_test.go')) continue
  const txt = fs.readFileSync(path.join(API_DIR, file), 'utf8')
  let m
  while ((m = reReg.exec(txt)) !== null) {
    const method = m[1].toLowerCase()
    const p = m[2]
    if (!routeMap.has(p)) routeMap.set(p, new Set())
    routeMap.get(p).add(method)
  }
}

let yaml = fs.readFileSync(OPENAPI_PATH, 'utf8').replace(/\r\n/g, '\n')
yaml = yaml.replace(/version:\s*1\.\d+\.\d+/, 'version: 1.0.14')

// Find paths already present in openapi.yaml
const existing = new Set()
const rePath = /^  (\/api\/v1\/[^\s:]+):/gm
let pm
while ((pm = rePath.exec(yaml)) !== null) existing.add(pm[1])

const additions = []
for (const p of [...routeMap.keys()].sort()) {
  if (existing.has(p)) continue
  const methods = [...routeMap.get(p)].sort()
  additions.push(`  ${p}:`)
  for (const meth of methods) {
    const tag = p.split('/')[3] || 'general'
    additions.push(`    ${meth}:`)
    additions.push(`      tags: [${tag}]`)
    additions.push(`      summary: "${meth.toUpperCase()} ${p}"`)
    additions.push(`      responses: { "200": { description: ok } }`)
  }
}

if (additions.length > 0) {
  yaml = yaml.trimEnd() + '\n' + additions.join('\n') + '\n'
}
fs.writeFileSync(OPENAPI_PATH, yaml)
console.log(`OpenAPI synced: total discovered routes=${routeMap.size}, newly appended=${additions.filter((l) => l.startsWith('  /')).length}`)
