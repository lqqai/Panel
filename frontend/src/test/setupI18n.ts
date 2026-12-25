// Make jsdom report a Chinese browser so tests that rely on the default UI language stay deterministic.
// Tests that exercise browser-language detection override these values explicitly.
Object.defineProperty(window.navigator, 'language', { value: 'zh-CN', configurable: true })
Object.defineProperty(window.navigator, 'languages', { value: ['zh-CN', 'zh'], configurable: true })
