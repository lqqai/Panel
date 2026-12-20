import { useEffect, useState } from 'react'
import { Button, Card, Chip, Input, Label } from '@heroui/react'
import { Plus, Shield, Trash2 } from 'lucide-react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroCheckbox, HeroSelect, Modal, useConfirmDialog } from '../UiPrimitives'

interface RoleItem {
  id: string
  name: string
  description: string
  permissions: Record<string, string[]>
  is_builtin: boolean
}

interface NodeOpt {
  id: string
  name: string
}

interface UserItem {
  id: string
  username: string
  role: string
  node_grants?: string[]
  container_grants?: Record<string, string[]>
}

export function AccessControl({
  users,
  onReload,
  toast,
}: {
  users: UserItem[]
  onReload: () => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  const { confirm, confirmDialog } = useConfirmDialog()
  const [roles, setRoles] = useState<RoleItem[]>([])
  const [modules, setModules] = useState<string[]>([])
  const [nodes, setNodes] = useState<NodeOpt[]>([])

  // Role modal
  const [roleModal, setRoleModal] = useState(false)
  const [editRoleId, setEditRoleId] = useState('')
  const [rName, setRName] = useState('')
  const [rDesc, setRDesc] = useState('')
  const [rPerms, setRPerms] = useState<Record<string, string[]>>({})

  // User grant modal
  const [grantUser, setGrantUser] = useState<UserItem | null>(null)
  const [gRole, setGRole] = useState('viewer')
  const [gAllNodes, setGAllNodes] = useState(true)
  const [gNodes, setGNodes] = useState<Record<string, boolean>>({})
  const [gContainers, setGContainers] = useState('')

  const load = async () => {
    try {
      const [rResp, nList] = await Promise.all([
        api<{ roles: RoleItem[]; modules: string[] }>('/api/v1/auth/roles', { nodeId: 'local' }),
        api<NodeOpt[]>('/api/v1/nodes', { nodeId: 'local', silentError: true }).catch(() => []),
      ])
      setRoles(rResp.roles || [])
      setModules(rResp.modules || [])
      setNodes(nList || [])
    } catch {
      // handled
    }
  }

  useEffect(() => {
    load()
  }, [])

  const openNewRole = () => {
    setEditRoleId('')
    setRName('')
    setRDesc('')
    setRPerms({})
    setRoleModal(true)
  }

  const openEditRole = (r: RoleItem) => {
    setEditRoleId(r.id)
    setRName(r.name)
    setRDesc(r.description)
    setRPerms(JSON.parse(JSON.stringify(r.permissions || {})))
    setRoleModal(true)
  }

  const togglePerm = (mod: string, act: string, checked: boolean) => {
    setRPerms((prev) => {
      const cur = new Set(prev[mod] || [])
      if (checked) cur.add(act)
      else cur.delete(act)
      const next = { ...prev }
      if (cur.size === 0) delete next[mod]
      else next[mod] = Array.from(cur)
      return next
    })
  }

  const saveRole = async () => {
    const path = editRoleId ? `/api/v1/auth/roles/${encodeURIComponent(editRoleId)}` : '/api/v1/auth/roles'
    await api(path, {
      method: editRoleId ? 'PUT' : 'POST',
      nodeId: 'local',
      body: JSON.stringify({ name: rName.trim(), description: rDesc.trim(), permissions: rPerms }),
    })
    toast(t('角色已保存', 'Role saved'))
    setRoleModal(false)
    load()
  }

  const deleteRole = (r: RoleItem) => {
    confirm({
      title: t('删除自定义角色', 'Delete Role'),
      message: t(`确认删除角色「${r.name}」？`, `Delete role "${r.name}"?`),
      danger: true,
      onConfirm: async () => {
        await api(`/api/v1/auth/roles/${encodeURIComponent(r.id)}`, { method: 'DELETE', nodeId: 'local', confirm: true })
        toast(t('角色已删除', 'Role deleted'))
        load()
      },
    })
  }

  const openGrant = (u: UserItem) => {
    setGrantUser(u)
    setGRole(u.role)
    const ng = u.node_grants || ['*']
    const isAll = ng.length === 0 || ng.includes('*')
    setGAllNodes(isAll)
    const m: Record<string, boolean> = {}
    if (!isAll) {
      for (const id of ng) m[id] = true
    }
    setGNodes(m)
    const cg = u.container_grants || {}
    setGContainers(Object.entries(cg).map(([nid, list]) => `${nid}:${list.join(',')}`).join('\n'))
  }

  const saveGrant = async () => {
    if (!grantUser) return
    const nodeGrants = gAllNodes ? ['*'] : Object.entries(gNodes).filter(([, v]) => v).map(([k]) => k)
    const contGrants: Record<string, string[]> = {}
    for (const raw of gContainers.split('\n')) {
      const ln = raw.trim()
      if (!ln) continue
      const idx = ln.indexOf(':')
      if (idx > 0) {
        const nid = ln.slice(0, idx).trim()
        const names = ln.slice(idx + 1).split(',').map((s) => s.trim()).filter(Boolean)
        if (nid && names.length > 0) contGrants[nid] = names
      }
    }
    await api(`/api/v1/auth/users/${encodeURIComponent(grantUser.id)}`, {
      method: 'PUT',
      nodeId: 'local',
      body: JSON.stringify({ role: gRole, node_grants: nodeGrants, container_grants: contGrants }),
    })
    toast(t('用户角色与节点授权已更新', 'User role & node grants updated'))
    setGrantUser(null)
    onReload()
  }

  return (
    <div className="space-y-4">
      <Card className="panel-card p-4 space-y-3">
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-2 font-semibold text-[13px]">
            <Shield className="w-4 h-4" />
            <span>{t('自定义角色与权限矩阵', 'Custom Roles & Permission Matrix')}</span>
          </div>
          <Button size="sm" variant="primary" onPress={openNewRole}>
            <Plus className="w-3.5 h-3.5 mr-1" />
            {t('新建角色', 'New Role')}
          </Button>
        </div>
        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-2.5">
          {roles.map((r) => (
            <div key={r.id} className="panel-surface p-3 rounded-xl space-y-2">
              <div className="flex items-center justify-between gap-2">
                <span className="font-semibold mono text-[12px]">{r.name}</span>
                <Chip size="sm" variant="soft" className="text-[10px]">
                  {r.is_builtin ? t('内置', 'Builtin') : t('自定义', 'Custom')}
                </Chip>
              </div>
              <div className="text-[11px] text-[var(--text-muted)] min-h-[28px]">{r.description || '-'}</div>
              <div className="flex flex-wrap gap-1">
                {Object.keys(r.permissions || {}).slice(0, 6).map((m) => (
                  <Chip key={m} size="sm" variant="soft" className="mono text-[9px]">{m}</Chip>
                ))}
                {Object.keys(r.permissions || {}).length > 6 && (
                  <Chip size="sm" variant="soft" className="mono text-[9px]">+{Object.keys(r.permissions || {}).length - 6}</Chip>
                )}
              </div>
              {!r.is_builtin && (
                <div className="flex justify-end gap-1.5 pt-1">
                  <Button size="sm" variant="outline" onPress={() => openEditRole(r)}>{t('编辑', 'Edit')}</Button>
                  <Button size="sm" variant="outline" className="text-red-500" onPress={() => deleteRole(r)}>
                    <Trash2 className="w-3.5 h-3.5" />
                  </Button>
                </div>
              )}
            </div>
          ))}
        </div>
      </Card>

      <Card className="panel-card p-4 space-y-2.5">
        <div className="font-semibold text-[13px]">{t('用户节点与容器授权', 'Per-User Node & Container Grants')}</div>
        <div className="space-y-2">
          {users.map((u) => {
            const ng = u.node_grants || ['*']
            const isAll = ng.length === 0 || ng.includes('*')
            return (
              <div key={u.id} className="panel-surface p-2.5 rounded-xl flex flex-wrap items-center justify-between gap-2 text-[12px]">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-medium mono">{u.username}</span>
                  <Chip size="sm" variant="soft" className="mono text-[10px]">{u.role}</Chip>
                  <span className="text-[11px] text-[var(--text-muted)]">
                    {isAll ? t('全部节点', 'All nodes') : t(`节点: ${ng.join(', ')}`, `Nodes: ${ng.join(', ')}`)}
                  </span>
                </div>
                <Button size="sm" variant="outline" onPress={() => openGrant(u)}>
                  {t('分配角色与节点', 'Edit Grants')}
                </Button>
              </div>
            )
          })}
        </div>
      </Card>

      {roleModal && (
        <Modal title={editRoleId ? t('编辑角色权限', 'Edit Role') : t('新建自定义角色', 'Create Custom Role')} onClose={() => setRoleModal(false)} widthClass="max-w-2xl">
          <div className="space-y-3">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
              <div>
                <Label className="text-[11px] mb-1 block">{t('角色标识（小写英文）', 'Role Name (lowercase)')}</Label>
                <Input className="mono h-8 w-full" placeholder="friend-ops" value={rName} onChange={(e) => setRName(e.target.value)} disabled={Boolean(editRoleId)} />
              </div>
              <div>
                <Label className="text-[11px] mb-1 block">{t('描述', 'Description')}</Label>
                <Input className="h-8 w-full" value={rDesc} onChange={(e) => setRDesc(e.target.value)} />
              </div>
            </div>
            <div className="max-h-72 overflow-y-auto border border-[var(--border)] rounded-xl">
              <table className="w-full text-[11px]">
                <thead className="sticky top-0 bg-[var(--surface-2)] border-b border-[var(--border)]">
                  <tr>
                    <th className="text-left p-2">{t('模块', 'Module')}</th>
                    <th className="text-center p-2">read</th>
                    <th className="text-center p-2">write</th>
                    <th className="text-center p-2">exec</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[var(--border)]">
                  {modules.map((m) => (
                    <tr key={m}>
                      <td className="p-2 mono">{m}</td>
                      {(['read', 'write', 'exec'] as const).map((act) => (
                        <td key={act} className="p-2 text-center">
                          <input
                            type="checkbox"
                            checked={(rPerms[m] || []).includes(act)}
                            onChange={(e) => togglePerm(m, act, e.target.checked)}
                          />
                        </td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => setRoleModal(false)}>{t('取消', 'Cancel')}</Button>
              <Button size="sm" variant="primary" onPress={saveRole}>{t('保存角色', 'Save Role')}</Button>
            </div>
          </div>
        </Modal>
      )}

      {grantUser && (
        <Modal title={`${t('授权配置', 'Grants')} · ${grantUser.username}`} onClose={() => setGrantUser(null)} widthClass="max-w-lg">
          <div className="space-y-3">
            <div>
              <Label className="text-[11px] mb-1 block">{t('所属角色', 'Role')}</Label>
              <HeroSelect
                value={gRole}
                onChange={setGRole}
                options={roles.map((r) => ({ value: r.name, label: r.name }))}
              />
            </div>
            <div className="space-y-2">
              <Label className="text-[11px] block">{t('可访问节点范围', 'Allowed Nodes')}</Label>
              <HeroCheckbox checked={gAllNodes} onChange={setGAllNodes} label={t('允许访问全部节点 (*)', 'All nodes (*)')} />
              {!gAllNodes && (
                <div className="flex flex-wrap gap-2 panel-surface p-2.5 rounded-lg">
                  {nodes.map((n) => (
                    <HeroCheckbox
                      key={n.id}
                      checked={Boolean(gNodes[n.id])}
                      onChange={(v) => setGNodes((prev) => ({ ...prev, [n.id]: v }))}
                      label={n.name}
                    />
                  ))}
                </div>
              )}
            </div>
            <div>
              <Label className="text-[11px] mb-1 block">
                {t('容器级白名单（可选，每行 node_id:容器1,容器2）', 'Container Allowlist (optional, node_id:c1,c2 per line)')}
              </Label>
              <textarea
                className="w-full min-h-[70px] rounded-lg border border-[var(--border)] bg-[var(--surface-2)] p-2 mono text-[11px]"
                placeholder="local:nginx,redis"
                value={gContainers}
                onChange={(e) => setGContainers(e.target.value)}
              />
            </div>
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => setGrantUser(null)}>{t('取消', 'Cancel')}</Button>
              <Button size="sm" variant="primary" onPress={saveGrant}>{t('保存授权', 'Save Grants')}</Button>
            </div>
          </div>
        </Modal>
      )}
      {confirmDialog}
    </div>
  )
}
