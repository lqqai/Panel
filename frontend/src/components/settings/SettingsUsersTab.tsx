import { useState } from 'react'
import { Button, Chip, Input } from '@heroui/react'
import { api, fmtTime } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { ConfirmDialog, HeroSelect, Modal, ViewportCard } from '../UiPrimitives'

export interface SettingsUserAccount {
  id: string
  username: string
  role: 'admin' | 'viewer'
  totp_enabled: boolean
  last_login_at: number
  last_login_ip: string
  created_at: number
}

export function SettingsUsersTab({
  users,
  onReload,
  toast,
}: {
  users: SettingsUserAccount[]
  onReload: () => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  const [userModal, setUserModal] = useState(false)
  const [uName, setUName] = useState('')
  const [uPass, setUPass] = useState('')
  const [uRole, setURole] = useState<'admin' | 'viewer'>('viewer')
  const [editPassUser, setEditPassUser] = useState<SettingsUserAccount | null>(null)
  const [editPassVal, setEditPassVal] = useState('')
  const [delUser, setDelUser] = useState<SettingsUserAccount | null>(null)

  return (
    <div className="flex-1 min-h-0 flex flex-col gap-3">
      <div className="flex items-center justify-between gap-2">
        <div className="text-[12px] text-[var(--text-muted)]">
          {t('多用户与只读 RBAC：viewer 仅允许查看监控/列表及修改本人密码与 2FA，禁止改动配置、执行终端或读取密钥。', 'Multi-user RBAC: viewer role allows read-only monitoring and own password/2FA only.')}
        </div>
        <Button size="sm" variant="primary" onPress={() => setUserModal(true)}>
          {t('+ 新增用户', '+ Add User')}
        </Button>
      </div>
      <ViewportCard className="min-h-[260px]">
        <div className="table-wrap">
          <table className="panel-table">
            <thead>
              <tr>
                <th>{t('用户名', 'Username')}</th>
                <th>{t('角色', 'Role')}</th>
                <th>2FA</th>
                <th>{t('最近登录', 'Last Login')}</th>
                <th className="text-right">{t('操作')}</th>
              </tr>
            </thead>
            <tbody>
              {users.map((u) => (
                <tr key={u.id}>
                  <td className="mono font-medium">{u.username}</td>
                  <td>
                    <Chip size="sm" variant="soft" color={u.role === 'admin' ? 'success' : 'default'} className="mono text-[10px]">
                      {u.role === 'admin' ? t('管理员 (admin)', 'admin') : t('只读 (viewer)', 'viewer')}
                    </Chip>
                  </td>
                  <td className="mono text-[11px]">{u.totp_enabled ? 'ON' : 'OFF'}</td>
                  <td className="mono text-[11px] text-[var(--text-muted)]">
                    {u.last_login_at ? `${fmtTime(u.last_login_at)} (${u.last_login_ip || '-'})` : '-'}
                  </td>
                  <td className="text-right whitespace-nowrap">
                    <div className="inline-flex items-center gap-1">
                      <Button
                        size="sm"
                        variant="outline"
                        onPress={async () => {
                          const nextRole = u.role === 'admin' ? 'viewer' : 'admin'
                          await api(`/api/v1/auth/users/${u.id}`, {
                            method: 'PUT',
                            nodeId: 'local',
                            confirm: true,
                            body: JSON.stringify({ role: nextRole }),
                          })
                          toast(t('角色已更新为 {role}', 'Role updated to {role}', { role: nextRole }))
                          onReload()
                        }}
                      >
                        {u.role === 'admin' ? t('设为只读', 'Set Viewer') : t('设为管理员', 'Set Admin')}
                      </Button>
                      <Button
                        size="sm"
                        variant="outline"
                        onPress={() => {
                          setEditPassUser(u)
                          setEditPassVal('')
                        }}
                      >
                        {t('改密', 'Password')}
                      </Button>
                      <Button size="sm" variant="outline" onPress={() => setDelUser(u)}>
                        {t('删除')}
                      </Button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </ViewportCard>

      {userModal && (
        <Modal title={t('新增面板用户', 'Create Panel User')} onClose={() => setUserModal(false)} widthClass="max-w-sm">
          <div className="space-y-3">
            <Input className="mono h-8 w-full" placeholder={t('用户名 (2-32位字母数字._-)', 'Username')} value={uName} onChange={(e) => setUName(e.target.value)} />
            <Input type="password" className="mono h-8 w-full" placeholder={t('初始密码 (>= 6位)', 'Password (>= 6 chars)')} value={uPass} onChange={(e) => setUPass(e.target.value)} />
            <HeroSelect
              value={uRole}
              onChange={(v) => setURole(v as typeof uRole)}
              options={[
                { value: 'viewer', label: t('只读角色 (viewer)', 'Read-Only (viewer)') },
                { value: 'admin', label: t('管理员 (admin)', 'Admin (admin)') },
              ]}
            />
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => setUserModal(false)}>{t('取消')}</Button>
              <Button
                size="sm"
                variant="primary"
                onPress={async () => {
                  await api('/api/v1/auth/users', {
                    method: 'POST',
                    nodeId: 'local',
                    body: JSON.stringify({ username: uName.trim(), password: uPass, role: uRole }),
                  })
                  toast(t('用户已创建', 'User created'))
                  setUserModal(false)
                  setUName('')
                  setUPass('')
                  onReload()
                }}
              >
                {t('创建', 'Create')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      {editPassUser && (
        <Modal title={t('重置用户密码 · {name}', 'Reset Password · {name}', { name: editPassUser.username })} onClose={() => setEditPassUser(null)} widthClass="max-w-sm">
          <div className="space-y-3">
            <Input type="password" className="mono h-8 w-full" placeholder={t('新密码 (>= 6位)', 'New password (>= 6 chars)')} value={editPassVal} onChange={(e) => setEditPassVal(e.target.value)} />
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => setEditPassUser(null)}>{t('取消')}</Button>
              <Button
                size="sm"
                variant="primary"
                onPress={async () => {
                  await api(`/api/v1/auth/users/${editPassUser.id}`, {
                    method: 'PUT',
                    nodeId: 'local',
                    confirm: true,
                    body: JSON.stringify({ password: editPassVal }),
                  })
                  toast(t('用户密码已重置', 'User password updated'))
                  setEditPassUser(null)
                  setEditPassVal('')
                }}
              >
                {t('更新密码', 'Update')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      <ConfirmDialog
        open={!!delUser}
        danger
        title={t('删除面板用户', 'Delete Panel User')}
        message={t('确认删除用户 {name}？该用户的登录会话将同时失效。', 'Delete user {name}?', { name: delUser?.username || '' })}
        onCancel={() => setDelUser(null)}
        onConfirm={async () => {
          if (!delUser) return
          await api(`/api/v1/auth/users/${delUser.id}`, { method: 'DELETE', nodeId: 'local', confirm: true })
          toast(t('已删除用户 {name}', 'Deleted {name}', { name: delUser.username }))
          setDelUser(null)
          onReload()
        }}
      />
    </div>
  )
}
