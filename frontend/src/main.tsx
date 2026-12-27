import React from 'react'
import ReactDOM from 'react-dom/client'
import App from './App'
import { ErrorBoundary } from './components/ErrorBoundary'
import { applyAccentTheme, loadAccentTheme, loadCustomAccentHex } from './lib/accentTheme'
import { I18nProvider } from './lib/i18n'
import './index.css'

applyAccentTheme(loadAccentTheme(), loadCustomAccentHex())

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <ErrorBoundary>
      <I18nProvider>
        <App />
      </I18nProvider>
    </ErrorBoundary>
  </React.StrictMode>,
)
