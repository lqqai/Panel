// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { CodeEditor, detectCodeLang, validateCodeSyntax } from './CodeEditor'
import { renderWithI18n } from '../test/renderHelper'

describe('CodeEditor helpers and component', () => {
  it('detects language from filename', () => {
    expect(detectCodeLang('docker-compose.yml')).toBe('yaml')
    expect(detectCodeLang('site.conf')).toBe('nginx')
    expect(detectCodeLang('config.json')).toBe('json')
    expect(detectCodeLang('.env')).toBe('env')
    expect(detectCodeLang('run.sh')).toBe('shell')
  })

  it('validates yaml, json, and nginx syntax', () => {
    expect(validateCodeSyntax('services:\n  app:\n    image: nginx\n', 'yaml')).toBeNull()
    expect(validateCodeSyntax('services:\n  app: [\n', 'yaml')).toBeTruthy()
    expect(validateCodeSyntax('{"ok":true}', 'json')).toBeNull()
    expect(validateCodeSyntax('{bad}', 'json')).toBeTruthy()
    expect(validateCodeSyntax('server { listen 80; }', 'nginx')).toBeNull()
    expect(validateCodeSyntax('server { listen 80;', 'nginx')).toBeTruthy()
  })

  it('renders line numbers and validation status', async () => {
    localStorage.setItem('panel_lang', 'zh')
    const rendered = await renderWithI18n(
      <CodeEditor
        value={'services:\n  app:\n    image: nginx:alpine'}
        onChange={() => {}}
        language="yaml"
      />,
    )
    expect(rendered.container.textContent).toContain('YAML 语法正常')
    expect(rendered.container.textContent).toContain('3 行')
    await rendered.unmount()
  })
})
