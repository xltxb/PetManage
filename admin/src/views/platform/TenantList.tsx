import { Fragment, useCallback, useEffect, useState, type FormEvent } from 'react'
import { Building2, KeyRound, Plus, Power, PowerOff, RefreshCw } from 'lucide-react'
import platform from '../../api/platform'
import { CardHeader, EmptyState, Notice } from '../../components/ui'
import { errorMessage } from '../../lib/http'
import { formatStoreDate } from '../../lib/storeTime'
import {
  MIN_PASSWORD_LENGTH, newTenantError, newTenantPayload, resetPasswordError, type NewTenantForm,
} from '../../lib/tenant'

interface Tenant {
  id: number
  code: string
  name: string
  status: number // 1 active, 2 disabled
  created_at: string
  store_count: number
  user_count: number
}

const emptyTenant: NewTenantForm = {
  code: '', name: '', store_name: '', admin_username: '', admin_display_name: '', admin_password: '',
}

const ACTIVE = 1

/** The platform console's merchant list: open, disable/enable and reset passwords. */
export default function TenantList() {
  const [tenants, setTenants] = useState<Tenant[]>([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [success, setSuccess] = useState('')
  const [busyId, setBusyId] = useState(0)

  const [form, setForm] = useState<NewTenantForm>(emptyTenant)
  const [creating, setCreating] = useState(false)
  const [formError, setFormError] = useState('')

  const [resetFor, setResetFor] = useState(0)
  const [reset, setReset] = useState({ username: '', password: '' })
  const [resetError, setResetError] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const { data } = await platform.get('/tenants')
      setTenants(Array.isArray(data.data) ? data.data : [])
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    load()
  }, [load])

  function feedback(ok: string) {
    setError('')
    setSuccess(ok)
  }

  async function createTenant(e: FormEvent) {
    e.preventDefault()
    setSuccess('')
    const problem = newTenantError(form)
    setFormError(problem)
    if (problem) return
    setCreating(true)
    try {
      const { data } = await platform.post('/tenants', newTenantPayload(form))
      feedback(`商户「${data.data?.name || form.name.trim()}」已开通，编码 ${data.data?.code || form.code.trim()}`)
      setForm(emptyTenant)
      await load()
    } catch (err) {
      setFormError(errorMessage(err))
    } finally {
      setCreating(false)
    }
  }

  async function toggleStatus(t: Tenant) {
    const disabling = t.status === ACTIVE
    if (disabling && !window.confirm(`确定停用商户「${t.name}」（${t.code}）吗？停用后该商户的员工将无法登录。`)) return
    setBusyId(t.id)
    setSuccess('')
    try {
      await platform.post(`/tenants/${t.id}/${disabling ? 'disable' : 'enable'}`)
      feedback(`商户「${t.name}」已${disabling ? '停用' : '启用'}`)
      await load()
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusyId(0)
    }
  }

  function openReset(t: Tenant) {
    setResetFor(resetFor === t.id ? 0 : t.id)
    setReset({ username: '', password: '' })
    setResetError('')
  }

  async function resetPassword(e: FormEvent, t: Tenant) {
    e.preventDefault()
    setSuccess('')
    const problem = resetPasswordError(reset)
    setResetError(problem)
    if (problem) return
    setBusyId(t.id)
    try {
      await platform.post(`/tenants/${t.id}/reset-password`, { username: reset.username.trim(), password: reset.password })
      feedback(`已重置商户「${t.name}」用户 ${reset.username.trim()} 的密码，账号已解锁`)
      setResetFor(0)
      setReset({ username: '', password: '' })
      await load()
    } catch (err) {
      setResetError(errorMessage(err))
    } finally {
      setBusyId(0)
    }
  }

  const set = (key: keyof NewTenantForm, value: string) => setForm((f) => ({ ...f, [key]: value }))

  return (
    <div className="space-y-5">
      <div className="toolbar">
        <div>
          <h2 className="font-serif text-[22px] font-semibold leading-tight text-[var(--color-ink)]">商户管理</h2>
          <div className="eyebrow mt-1">Tenants · 开通 · 停用 · 重置密码</div>
        </div>
        <button className="btn btn-soft" disabled={loading} onClick={() => { setError(''); setSuccess(''); load() }}>
          <RefreshCw size={15} />
          刷新
        </button>
      </div>

      {error && <Notice kind="error">{error}</Notice>}
      {success && <Notice kind="success">{success}</Notice>}

      <div className="grid grid-cols-1 items-start gap-5 xl:grid-cols-[1.7fr_1fr]">
        <div className="kpi-card min-w-0">
          <CardHeader title="商户列表" sub={`Tenants · ${tenants.length} 家`} />
          {loading && tenants.length === 0 ? (
            <div className="loading">加载中...</div>
          ) : tenants.length === 0 ? (
            <EmptyState>暂无商户</EmptyState>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-sm" aria-label="商户列表">
                <thead>
                  <tr className="border-b border-[var(--color-line)] text-left">
                    {['商户编码', '商户名称', '状态', '门店', '员工', '开通日期', '操作'].map((h) => (
                      <th key={h} scope="col" className={`eyebrow py-2 pr-3 font-normal ${h === '操作' ? 'text-right' : ''}`}>{h}</th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {tenants.map((t) => {
                    const active = t.status === ACTIVE
                    const busy = busyId === t.id
                    return (
                      <Fragment key={t.id}>
                        <tr className="border-b border-[var(--color-line)] last:border-0">
                          <td className="num py-3 pr-3">{t.code}</td>
                          <td className="py-3 pr-3 font-semibold">{t.name}</td>
                          <td className="py-3 pr-3">
                            <span className={`status-badge ${active ? 'status-done' : 'status-void'}`}>{active ? '正常' : '已停用'}</span>
                          </td>
                          <td className="num py-3 pr-3">{t.store_count}</td>
                          <td className="num py-3 pr-3">{t.user_count}</td>
                          <td className="num py-3 pr-3 muted">{formatStoreDate(t.created_at)}</td>
                          <td className="py-3">
                            <span className="flex justify-end gap-2">
                              <button
                                className={`btn btn-sm ${active ? 'btn-outline-berry' : 'btn-outline-pine'}`}
                                disabled={busy}
                                onClick={() => toggleStatus(t)}
                                aria-label={`${active ? '停用' : '启用'} ${t.code}`}
                              >
                                {active ? <PowerOff size={13} /> : <Power size={13} />}
                                {active ? '停用' : '启用'}
                              </button>
                              <button
                                className="btn btn-soft btn-sm"
                                disabled={busy}
                                onClick={() => openReset(t)}
                                aria-expanded={resetFor === t.id}
                                aria-label={`重置密码 ${t.code}`}
                              >
                                <KeyRound size={13} />
                                重置密码
                              </button>
                            </span>
                          </td>
                        </tr>
                        {resetFor === t.id && (
                          <tr className="border-b border-[var(--color-line)] bg-[var(--color-paper)]">
                            <td colSpan={7} className="px-3 py-3">
                              <form className="flex flex-wrap items-end gap-3" onSubmit={(e) => resetPassword(e, t)} aria-label={`重置商户 ${t.code} 的用户密码`}>
                                <label className="label w-44">用户名
                                  <input
                                    value={reset.username}
                                    onChange={(e) => setReset((r) => ({ ...r, username: e.target.value }))}
                                    className="field"
                                    placeholder="该商户的用户名"
                                    aria-label="重置密码用户名"
                                    autoComplete="off"
                                    autoFocus
                                  />
                                </label>
                                <label className="label w-44">新密码
                                  <input
                                    value={reset.password}
                                    onChange={(e) => setReset((r) => ({ ...r, password: e.target.value }))}
                                    type="password"
                                    className="field"
                                    placeholder={`至少 ${MIN_PASSWORD_LENGTH} 位`}
                                    aria-label="新密码"
                                    autoComplete="new-password"
                                  />
                                </label>
                                <button className="btn btn-primary btn-sm" disabled={busy}>{busy ? '提交中...' : '确认重置'}</button>
                                <button type="button" className="btn btn-soft btn-sm" onClick={() => setResetFor(0)}>取消</button>
                                {resetError && <div className="basis-full"><Notice kind="error">{resetError}</Notice></div>}
                              </form>
                            </td>
                          </tr>
                        )}
                      </Fragment>
                    )
                  })}
                </tbody>
              </table>
            </div>
          )}
        </div>

        <form className="kpi-card space-y-3" onSubmit={createTenant} aria-label="开通商户表单" noValidate>
          <CardHeader
            title={
              <span className="flex items-center gap-2.5">
                <span className="icon-tile tone-coral h-8 w-8"><Building2 size={16} /></span>
                开通商户
              </span>
            }
            sub="New tenant · 首个门店与管理员"
          />
          <div className="form-grid">
            <label className="label">商户编码
              <input value={form.code} onChange={(e) => set('code', e.target.value)} className="field num" placeholder="如 paw-sh" autoComplete="off" spellCheck={false} />
            </label>
            <label className="label">商户名称
              <input value={form.name} onChange={(e) => set('name', e.target.value)} className="field" placeholder="如 爪迹宠物上海" />
            </label>
          </div>
          <p className="text-xs muted">商户编码 2-32 位小写字母、数字、- 或 _，员工登录时填写，开通后不可修改。</p>
          <label className="label">首个门店名称
            <input value={form.store_name} onChange={(e) => set('store_name', e.target.value)} className="field" placeholder="如 徐汇店" />
          </label>
          <div className="form-grid">
            <label className="label">管理员用户名
              <input value={form.admin_username} onChange={(e) => set('admin_username', e.target.value)} className="field" autoComplete="off" />
            </label>
            <label className="label">管理员姓名（选填）
              <input value={form.admin_display_name} onChange={(e) => set('admin_display_name', e.target.value)} className="field" aria-label="管理员姓名" />
            </label>
          </div>
          <label className="label">管理员密码
            <input value={form.admin_password} onChange={(e) => set('admin_password', e.target.value)} type="password" className="field" placeholder={`至少 ${MIN_PASSWORD_LENGTH} 位`} autoComplete="new-password" />
          </label>
          <p className="text-xs muted">管理员的角色为商户管理员。开通时会建好首个门店，以及默认的会员等级、服务分类、房型和门店设置。</p>
          {formError && <Notice kind="error">{formError}</Notice>}
          <button className="btn btn-primary btn-block" disabled={creating}>
            <Plus size={16} />
            {creating ? '开通中...' : '开通商户'}
          </button>
        </form>
      </div>
    </div>
  )
}
