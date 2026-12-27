#!/usr/bin/env node
/**
 * i18n-audit: 扫描 frontend/src 下 ts/tsx 中的中文文案，对照英文字典报告缺失英文的条目。
 *
 * 用法:
 *   node scripts/i18n-audit.mjs                 # 文本报告（按文件分组 + 统计）
 *   node scripts/i18n-audit.mjs --json          # JSON 输出
 *   node scripts/i18n-audit.mjs --only=t        # 仅 t('中文') 单参数调用
 *   node scripts/i18n-audit.mjs --only=literal  # 仅 t() 之外的中文字面量 / JSX 文本
 *   node scripts/i18n-audit.mjs --exclude=components/logs,components/cost
 *   node scripts/i18n-audit.mjs --max-missing=0 # 缺失数超过阈值时退出码为 1（可用于 CI）
 *   node scripts/i18n-audit.mjs --verbose       # 同时列出已覆盖条目数量明细
 *
 * 分类:
 *   t-missing        t('中文') / t('中文', {vars}) 的 key 不在 EN_DICT 中（英文环境会回退显示中文）
 *   literal-missing  t() 之外的中文字面量 / JSX 文本 / 属性文案，且字面量本身不是 EN_DICT 的 key
 *   literal-dict     t() 之外的中文字面量，但已是 EN_DICT 的 key（视为经 t(变量)/translateDynamic 翻译，OK）
 *   covered          t('中文', 'English') 双参数形式或 t('中文') 且 EN_DICT 命中
 *
 * 忽略: 注释、import/export from、console.*、双语对象 {zh:..., en:...}、依赖 lang 的三元表达式、
 *       *.test.ts(x)、locales/ 目录本身、搜索关键词字段(keywords/aliases)、includes()/startsWith() 等逻辑判断。
 *       需要有意保留中文的位置（如后端默认值、生成的配置注释）可在同行或上一行加 `// i18n-ignore`。
 *
 * 无新依赖：复用 frontend/node_modules 里的 typescript 做 AST 解析。
 */
import fs from 'node:fs'
import path from 'node:path'
import { createRequire } from 'node:module'
import { fileURLToPath } from 'node:url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(__dirname, '..')
const FRONT = path.join(ROOT, 'frontend')
const SRC = path.join(FRONT, 'src')
const LOCALES = path.join(SRC, 'lib', 'locales')

const requireFromFrontend = createRequire(path.join(FRONT, 'package.json'))
let ts
try {
  ts = requireFromFrontend('typescript')
} catch {
  console.error('找不到 typescript，请先在 frontend 目录执行 pnpm install')
  process.exit(2)
}

const args = process.argv.slice(2)
const flag = (n) => args.includes(`--${n}`)
const opt = (n) => {
  const a = args.find((x) => x.startsWith(`--${n}=`))
  return a ? a.slice(n.length + 3) : undefined
}
const asJson = flag('json')
const only = opt('only')
const excludes = (opt('exclude') || '').split(',').map((s) => s.trim().replace(/\\/g, '/')).filter(Boolean)
const maxMissing = opt('max-missing') !== undefined ? Number(opt('max-missing')) : undefined

const HAN = /[\u3400-\u9fff\uf900-\ufaff]/

function walk(dir, out = []) {
  for (const ent of fs.readdirSync(dir, { withFileTypes: true })) {
    const p = path.join(dir, ent.name)
    if (ent.isDirectory()) {
      if (ent.name === 'node_modules' || ent.name === 'locales') continue
      walk(p, out)
    } else if (/\.(ts|tsx)$/.test(ent.name) && !/\.(test|spec)\.(ts|tsx)$/.test(ent.name) && !ent.name.endsWith('.d.ts') && !(ent.name === 'i18n.tsx' && path.basename(dir) === 'lib')) {
      out.push(p)
    }
  }
  return out
}

const dict = new Map()
const patterns = []

/** 读取 locales/*.ts 中所有对象字面量的 string 键值（EN_DICT / EN_EXTRA 及其拆分文件）与 EN_PATTERNS */
function loadDict() {
  if (!fs.existsSync(LOCALES)) return dict
  for (const f of fs.readdirSync(LOCALES)) {
    if (!/^en(\..+)?\.ts$/.test(f) || /\.test\./.test(f)) continue
    const text = fs.readFileSync(path.join(LOCALES, f), 'utf8')
    const sf = ts.createSourceFile(f, text, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS)
    const visit = (node) => {
      if (ts.isVariableDeclaration(node) && node.name.getText(sf).startsWith('EN_') && node.initializer) {
        const name = node.name.getText(sf)
        if (name === 'ERROR_CODE_EN') return
        let init = node.initializer
        if (ts.isAsExpression(init) || ts.isSatisfiesExpression?.(init)) init = init.expression
        if (ts.isObjectLiteralExpression(init)) {
          for (const p of init.properties) {
            if (ts.isPropertyAssignment(p) && (ts.isStringLiteral(p.name) || ts.isNoSubstitutionTemplateLiteral(p.name))) {
              const v = p.initializer
              if (ts.isStringLiteral(v) || ts.isNoSubstitutionTemplateLiteral(v)) {
                if (name === 'EN_PATTERNS') {
                  const src = p.name.text
                    .split(/(\{\w+\})/)
                    .map((part) => (/^\{\w+\}$/.test(part) ? '[\\s\\S]+?' : part.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')))
                    .join('')
                  patterns.push(new RegExp(`^${src}$`))
                } else dict.set(p.name.text, v.text)
              }
            }
          }
        }
      }
      ts.forEachChild(node, visit)
    }
    visit(sf)
  }
  return dict
}

loadDict()
const covers = (s) => dict.has(s) || patterns.some((re) => re.test(s))

function isStringy(n) {
  return ts.isStringLiteral(n) || ts.isNoSubstitutionTemplateLiteral(n) || ts.isTemplateExpression(n)
}

function textOf(n, sf) {
  if (ts.isStringLiteral(n) || ts.isNoSubstitutionTemplateLiteral(n)) return n.text
  return n.getText(sf).slice(1, -1) // 模板字符串：保留 ${} 原样
}

function isTCall(n) {
  return ts.isCallExpression(n) && ts.isIdentifier(n.expression) && (n.expression.text === 't' || n.expression.text === 'tk')
}

function hasLangGuard(node, sf) {
  // 祖先里存在 lang === 'zh'/'en' 之类三元/逻辑表达式，视为手动双语
  for (let p = node.parent; p; p = p.parent) {
    if (ts.isConditionalExpression(p) && /\blang\b|\bisEn\b|\bisZh\b|\ben\b|\bzh\b/.test(p.condition.getText(sf))) return true
    if (ts.isBinaryExpression(p) && /\blang\b/.test(p.left.getText(sf)) && /===|!==/.test(p.operatorToken.getText(sf))) return true
    if (ts.isFunctionLike(p) || ts.isSourceFile(p)) break
  }
  return false
}

function inBilingualObject(node, sf) {
  for (let p = node.parent; p; p = p.parent) {
    if (ts.isObjectLiteralExpression(p)) {
      const names = p.properties.map((x) => (x.name ? x.name.getText(sf).replace(/['"]/g, '') : ''))
      if (names.some((x) => /^(en|.+En|.+_en)$/.test(x)) && names.some((x) => /^(zh|cn|.+Zh|.+_zh)$/.test(x))) return true
      return false
    }
    if (ts.isFunctionLike(p) || ts.isSourceFile(p)) break
  }
  return false
}

function inIgnoredCall(node) {
  for (let p = node.parent; p; p = p.parent) {
    if (ts.isCallExpression(p)) {
      const e = p.expression
      if (ts.isPropertyAccessExpression(e) && ts.isIdentifier(e.expression) && e.expression.text === 'console') return true
      // 逻辑判断用字面量（如 msg.includes('登录状态已过期')）不是展示文案
      if (ts.isPropertyAccessExpression(e) && /^(includes|startsWith|endsWith|indexOf|test|match|split|replace|replaceAll)$/.test(e.name.text) && p.arguments.some((a) => a === node || (a.pos <= node.pos && a.end >= node.end))) return true
      if (ts.isIdentifier(e) && e.text === 'tt') return true
    }
    if (ts.isImportDeclaration(p) || ts.isExportDeclaration(p)) return true
    if (ts.isFunctionLike(p) || ts.isSourceFile(p)) break
  }
  return false
}

/** 向上找包住该节点的最近 t() 调用（节点必须是其第 0 个参数）。 */
function enclosingT(node) {
  const p = node.parent
  if (p && isTCall(p) && p.arguments[0] === node) return p
  return undefined
}

function scan(file) {
  const text = fs.readFileSync(file, 'utf8')
  const sf = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true, file.endsWith('.tsx') ? ts.ScriptKind.TSX : ts.ScriptKind.TS)
  const items = []
  let covered = 0
  const rel = path.relative(SRC, file).replace(/\\/g, '/')
  const lineOf = (n) => sf.getLineAndCharacterOfPosition(n.getStart(sf)).line + 1

  const lines = text.split(/\r?\n/)
  const ignored = (n) => {
    const ln = sf.getLineAndCharacterOfPosition(n.getStart(sf)).line
    return /i18n-ignore/.test(lines[ln] || '') || /i18n-ignore/.test(lines[ln - 1] || '')
  }

  const push = (kind, n, key) => {
    if (ignored(n)) return
    items.push({ kind, line: lineOf(n), text: key })
  }

  const visit = (node) => {
    // t(...) 调用
    if (isTCall(node) && node.arguments.length > 0) {
      const a0 = node.arguments[0]
      if (isStringy(a0) && HAN.test(textOf(a0, sf))) {
        const key = textOf(a0, sf)
        const a1 = node.arguments[1]
        if (a1 && isStringy(a1)) covered++
        else if (ts.isTemplateExpression(a0)) push('t-missing', a0, key)
        else if (covers(key)) covered++
        else push('t-missing', a0, key)
      }
      // 继续遍历后续参数（第 0 个参数已处理，跳过避免重复）
      for (let i = 1; i < node.arguments.length; i++) visit(node.arguments[i])
      return
    }

    let handled = false
    if (ts.isJsxText(node)) {
      const s = node.text.replace(/\s+/g, ' ').trim()
      if (s && HAN.test(s)) {
        if (covers(s)) covered++
        else push('literal-missing', node, s)
      }
      handled = true
    } else if (isStringy(node) && !ts.isTemplateSpan(node.parent) && !(ts.isLiteralTypeNode(node.parent))) {
      // 过滤：import/export 路径、属性名、双语对象、lang 守卫、console
      let s = textOf(node, sf)
      if (ts.isTemplateExpression(node)) {
        // 仅检查模板的静态部分；嵌入的 ${t('中','En')} 由子节点单独处理
        s = [node.head.text, ...node.templateSpans.map((sp) => sp.literal.text)].join('${…}')
      }
      if (HAN.test(s)) {
        const parent = node.parent
        const isPropName = parent && (ts.isPropertyAssignment(parent) || ts.isPropertySignature?.(parent)) && parent.name === node
        // 搜索关键词字段（故意中英混写，不显示给用户）
        const isCaseText = parent && ts.isPropertyAssignment(parent) && /^(keywords?|aliases|search|hay|searchKeywords)$/i.test(parent.name.getText(sf))
        if (!isPropName && !isCaseText && !inIgnoredCall(node) && !inBilingualObject(node, sf) && !hasLangGuard(node, sf)) {
          const trimmed = s.trim()
          // 生成的配置文件注释（# 开头，YAML/TOML）不属于 UI 文案
          if (trimmed && !trimmed.startsWith('#')) {
            if (covers(trimmed) || covers(s)) covered++
            else if (ts.isTemplateExpression(node)) push('literal-missing', node, s)
            else push('literal-missing', node, s)
          }
        }
      }
      handled = ts.isTemplateExpression(node) ? false : true
    }
    if (!handled || ts.isTemplateExpression(node)) ts.forEachChild(node, visit)
  }
  visit(sf)
  return { file: rel, items, covered }
}

const files = walk(SRC).filter((f) => {
  const rel = path.relative(SRC, f).replace(/\\/g, '/')
  return !excludes.some((e) => rel === e || rel.startsWith(e.endsWith('/') ? e : e + '/') || rel.includes(e))
})

const results = files.map(scan)
const filtered = results
  .map((r) => ({
    ...r,
    items: r.items.filter((i) => !only || (only === 't' ? i.kind === 't-missing' : only === 'literal' ? i.kind === 'literal-missing' : true)),
  }))
  .filter((r) => r.items.length > 0)

const stats = {
  files: files.length,
  dictEntries: dict.size,
  covered: results.reduce((a, r) => a + r.covered, 0),
  tMissing: results.reduce((a, r) => a + r.items.filter((i) => i.kind === 't-missing').length, 0),
  literalMissing: results.reduce((a, r) => a + r.items.filter((i) => i.kind === 'literal-missing').length, 0),
}
stats.totalMissing = stats.tMissing + stats.literalMissing
const uniqueMissing = new Set(results.flatMap((r) => r.items.map((i) => i.text)))
stats.uniqueMissingKeys = uniqueMissing.size

if (asJson) {
  console.log(JSON.stringify({ stats, files: filtered.map((r) => ({ file: r.file, missing: r.items })) }, null, 2))
} else {
  for (const r of filtered.sort((a, b) => b.items.length - a.items.length)) {
    console.log(`\n${r.file}  (${r.items.length})`)
    for (const i of r.items) console.log(`  L${i.line}\t[${i.kind}]\t${i.text.length > 90 ? i.text.slice(0, 90) + '…' : i.text}`)
  }
  console.log('\n===== i18n audit =====')
  console.log(`扫描文件         : ${stats.files}`)
  console.log(`EN 字典条目      : ${stats.dictEntries}`)
  console.log(`已覆盖           : ${stats.covered}`)
  console.log(`t() 缺英文       : ${stats.tMissing}`)
  console.log(`硬编码中文缺英文 : ${stats.literalMissing}`)
  console.log(`缺失合计         : ${stats.totalMissing}（去重 ${stats.uniqueMissingKeys}）`)
}

if (maxMissing !== undefined && stats.totalMissing > maxMissing) process.exit(1)
