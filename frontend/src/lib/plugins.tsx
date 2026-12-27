import React, { createContext, useCallback, useContext, useEffect, useState } from 'react'
import { api } from './api'

interface PluginsCtx {
  state: Record<string, boolean>
  isEnabled: (id: string) => boolean
  reloadPlugins: () => Promise<void>
}

const PluginsContext = createContext<PluginsCtx>({
  state: {},
  isEnabled: () => true,
  reloadPlugins: async () => {},
})

export function PluginsProvider({ children, enabled = true }: { children: React.ReactNode; enabled?: boolean }) {
  const [state, setState] = useState<Record<string, boolean>>({})

  const reloadPlugins = useCallback(async () => {
    if (!enabled) return
    try {
      const res = await api<{ state?: Record<string, boolean> }>('/api/v1/plugins', { nodeId: 'local', silentError: true })
      if (res?.state) setState(res.state)
    } catch {
      // Keep default-enabled fallback when unavailable (e.g. demo mode / viewer).
    }
  }, [enabled])

  useEffect(() => {
    void reloadPlugins()
  }, [reloadPlugins])

  const isEnabled = useCallback(
    (id: string) => {
      if (Object.prototype.hasOwnProperty.call(state, id)) return state[id]
      return true
    },
    [state],
  )

  return <PluginsContext.Provider value={{ state, isEnabled, reloadPlugins }}>{children}</PluginsContext.Provider>
}

export function usePlugins() {
  return useContext(PluginsContext)
}
