import React, { act } from 'react'
import { createRoot, Root } from 'react-dom/client'
import { I18nProvider } from '../lib/i18n'

// Configure React 19 testing act flag and basic browser shims for jsdom.
export function setupJsdomShims() {
  ;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
  if (typeof globalThis.ResizeObserver === 'undefined') {
    globalThis.ResizeObserver = class {
      observe() {}
      unobserve() {}
      disconnect() {}
    }
  }
  if (typeof window !== 'undefined' && !window.matchMedia) {
    window.matchMedia = () =>
      ({
        matches: false,
        media: '',
        onchange: null,
        addListener: () => {},
        removeListener: () => {},
        addEventListener: () => {},
        removeEventListener: () => {},
        dispatchEvent: () => false,
      }) as MediaQueryList
  }
  if (typeof HTMLElement !== 'undefined' && !HTMLElement.prototype.scrollTo) {
    HTMLElement.prototype.scrollTo = () => {}
  }
}

export interface Rendered {
  container: HTMLDivElement
  rerender: (node: React.ReactElement) => Promise<void>
  unmount: () => Promise<void>
}

export async function renderWithI18n(node: React.ReactElement): Promise<Rendered> {
  setupJsdomShims()
  const container = document.createElement('div')
  document.body.appendChild(container)
  const root: Root = createRoot(container)
  await act(async () => {
    root.render(<I18nProvider>{node}</I18nProvider>)
  })
  return {
    container,
    rerender: async (next: React.ReactElement) => {
      await act(async () => {
        root.render(<I18nProvider>{next}</I18nProvider>)
      })
    },
    unmount: async () => {
      await act(async () => {
        root.unmount()
      })
      container.remove()
    },
  }
}

export function findButtonByText(container: HTMLElement, text: string): HTMLButtonElement | undefined {
  return Array.from(container.querySelectorAll('button')).find((b) =>
    (b.textContent || '').includes(text),
  ) as HTMLButtonElement | undefined
}
