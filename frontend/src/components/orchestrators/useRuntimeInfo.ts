import { useCallback, useEffect, useRef, useState } from 'react'
import { api } from '../../lib/api'
import type { RuntimeInfo } from './orchestratorTypes'

/**
 * Loads GET /api/v1/runtime/info for the active node and refreshes when the node changes,
 * a background task finishes (e.g. a K3s install) or the caller asks for it.
 */
export function useRuntimeInfo(): { info: RuntimeInfo | null; loaded: boolean; reload: () => Promise<void> } {
  const [info, setInfo] = useState<RuntimeInfo | null>(null)
  const [loaded, setLoaded] = useState(false)
  const seq = useRef(0)

  const reload = useCallback(async () => {
    const mine = ++seq.current
    try {
      const res = await api<RuntimeInfo>('/api/v1/runtime/info', { silentError: true })
      if (mine === seq.current) setInfo(res)
    } catch {
      if (mine === seq.current) setInfo(null)
    } finally {
      if (mine === seq.current) setLoaded(true)
    }
  }, [])

  useEffect(() => {
    const ref = seq
    void reload()
    const onChange = () => {
      setInfo(null)
      void reload()
    }
    const onTask = () => void reload()
    window.addEventListener('panel:node-changed', onChange)
    window.addEventListener('panel:task-finished', onTask)
    return () => {
      ref.current++
      window.removeEventListener('panel:node-changed', onChange)
      window.removeEventListener('panel:task-finished', onTask)
    }
  }, [reload])

  return { info, loaded, reload }
}
