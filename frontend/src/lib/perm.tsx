import React, { createContext, useContext } from 'react'

export interface PermState {
  role: string
  isAdmin: boolean
  isViewer: boolean
  permissions: Record<string, string[]>
  nodeGrants: string[]
  containerGrants: Record<string, string[]>
  can: (module: string, action?: 'read' | 'write' | 'exec') => boolean
  canNode: (nodeId: string) => boolean
}

export function evalPerm(
  isAdmin: boolean,
  permissions: Record<string, string[]> | undefined,
  module: string,
  action: 'read' | 'write' | 'exec' = 'read',
  fallbackViewer = false,
): boolean {
  if (isAdmin) return true
  if (module === 'self') return true
  if (permissions && Object.keys(permissions).length > 0) {
    const wild = permissions['*'] || []
    if (wild.includes('*') || wild.includes(action)) return true
    const mod = permissions[module] || []
    if (mod.includes('*') || mod.includes(action)) return true
    return false
  }
  return fallbackViewer && action === 'read'
}

export function evalNodeGrant(isAdmin: boolean, nodeGrants: string[] | undefined, nodeId: string): boolean {
  if (isAdmin) return true
  if (!nodeGrants || nodeGrants.length === 0) return true
  return nodeGrants.includes('*') || nodeGrants.includes(nodeId)
}

const defaultState: PermState = {
  role: 'viewer',
  isAdmin: false,
  isViewer: true,
  permissions: { '*': ['read'] },
  nodeGrants: ['*'],
  containerGrants: {},
  can: () => false,
  canNode: () => true,
}

const PermContext = createContext<PermState>(defaultState)

export function PermProvider({
  role,
  isAdmin,
  permissions,
  nodeGrants,
  containerGrants,
  children,
}: {
  role: string
  isAdmin?: boolean
  permissions?: Record<string, string[]>
  nodeGrants?: string[]
  containerGrants?: Record<string, string[]>
  children: React.ReactNode
}) {
  const admin = isAdmin ?? role === 'admin'
  const viewer = role === 'viewer'
  const perms = permissions || (admin ? { '*': ['read', 'write', 'exec'] } : viewer ? { '*': ['read'] } : {})
  const grants = nodeGrants && nodeGrants.length > 0 ? nodeGrants : ['*']
  const cGrants = containerGrants || {}

  const value: PermState = {
    role,
    isAdmin: admin,
    isViewer: viewer,
    permissions: perms,
    nodeGrants: grants,
    containerGrants: cGrants,
    can: (mod, act = 'read') => evalPerm(admin, perms, mod, act, viewer),
    canNode: (nid) => evalNodeGrant(admin, grants, nid),
  }
  return <PermContext.Provider value={value}>{children}</PermContext.Provider>
}

export function usePerm() {
  return useContext(PermContext)
}
