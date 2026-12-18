import { Fragment, useCallback, useEffect, useState, type FormEvent } from 'react'
import { Building2, KeyRound, Pencil, Plus, Power, PowerOff, RefreshCw, UserRoundPlus } from 'lucide-react'
import client from '../../api/client'
import { CardHeader, EmptyState, Notice } from '../../components/ui'
import { useAuthStore } from '../../stores/auth'
import { errorMessage } from '../../lib/http'
import { MIN_PASSWORD_LENGTH, passwordError } from '../../lib/tenant'
import {
  ACTIVE, DISABLED, canManageStaff, canManageStores, editStaffError, newStaffError, newStaffPayload, newStoreError,
  newStorePayload, roleChip, roleStores, selectionFromRoles, rolesPayload, staffUpdatePayload, storeNameError,
  storeUpdatePayload, type NewStaffForm, type RoleOption, type RoleSelection, type StaffRow, type StoreForm,
  type StoreRow,
} from '../../lib/staff'

const emptyStaff: NewStaffForm = { username: '', display_name: '', phone: '', password: '' }
const emptyStore: StoreForm = { code: '', name: '', phone: '', address: '' }

/** 门店与员工: stores (商户管理员 only) and staff accounts with their roles. */
export default function StaffView() {
  const role = useAuthStore((s) => s.currentRole)
  if (!canManageStaff(role)) {
    return (
      <div className="kpi-card">
        <EmptyState>没有权限 · 仅商户管理员和店长可以管理门店与员工</EmptyState>
      </div>
    )
  }
  return <StaffManager isSuper={canManageStores(role)} />
}

type Panel = { id: number; kind: 'edit' | 'reset' } | null

function StaffManager({ isSuper }: { isSuper: boolean }) {
  const currentStoreId = useAuthStore((s) => s.currentStoreId)
  const authStores = useAuthStore((s) => s.stores)
  const tryRefresh = useAuthStore((s) => s.tryRefresh)
  const currentStoreName = authStores.find((s) => s.id === currentStoreId)?.name || '当前门店'

  const [staff, setStaff] = useState<StaffRow[]>([])
  const [stores, setStores] = useState<StoreRow[]>([])
  const [roles, setRoles] = useState<RoleOption[]>([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [success, setSuccess] = useState('')

  // New staff
  const [staffForm, setStaffForm] = useState<NewStaffForm>(emptyStaff)
  const [staffSel, setStaffSel] = useState<RoleSelection>({})
  const [staffFormError, setStaffFormError] = useState('')
  const [creatingStaff, setCreatingStaff] = useState(false)

  // Per-row staff panels
  const [busyUser, setBusyUser] = useState(0)
  const [panel, setPanel] = useState<Panel>(null)
  const [edit, setEdit] = useState({ display_name: '', phone: '' })
  const [editSel, setEditSel] = useState<RoleSelection>({})
  const [resetPwd, setResetPwd] = useState('')
  const [panelError, setPanelError] = useState('')

  // Stores
  const [storeForm, setStoreForm] = useState<StoreForm>(emptyStore)
  const [storeFormError, setStoreFormError] = useState('')
  const [creatingStore, setCreatingStore] = useState(false)
  const [busyStore, setBusyStore] = useState(0)
  const [storeEditFor, setStoreEditFor] = useState(0)
  const [storeEdit, setStoreEdit] = useState({ name: '', phone: '', address: '' })
  const [storeEditError, setStoreEditError] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const [staffRes, rolesRes, storesRes] = await Promise.all([
        client.get('/staff'),
        client.get('/roles'),
        isSuper ? client.get('/stores') : Promise.resolve(null),
      ])
      setStaff(Array.isArray(staffRes.data.data) ? staffRes.data.data : [])
      setRoles(Array.isArray(rolesRes.data.data) ? rolesRes.data.data : [])
      if (storesRes) setStores(Array.isArray(storesRes.data.data) ? storesRes.data.data : [])
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setLoading(false)
    }
  }, [isSuper])

  useEffect(() => {
    load()
  }, [load])

  function feedback(ok: string) {
    setError('')
    setSuccess(ok)
  }

  // ---------- Staff ----------

  async function createStaff(e: FormEvent) {
    e.preventDefault()
    setSuccess('')
    const selection = isSuper ? staffSel : { [currentStoreId]: staffSel[currentStoreId] ?? '' }
    const problem = newStaffError(staffForm, selection)
    setStaffFormError(problem)
    if (problem) return
    setCreatingStaff(true)
    try {
      const { data } = await client.post('/staff', newStaffPayload(staffForm, selection))
      feedback(`员工「${data.data?.display_name || staffForm.display_name.trim()}」（${data.data?.username || staffForm.username.trim()}）已新增`)
      setStaffForm(emptyStaff)
      setStaffSel({})
      await load()
    } catch (err) {
      setStaffFormError(errorMessage(err))
    } finally {
      setCreatingStaff(false)
    }
  }

  function openEdit(u: StaffRow) {
    if (panel?.id === u.id && panel.kind === 'edit') {
      setPanel(null)
      return
    }
    setPanel({ id: u.id, kind: 'edit' })
    setEdit({ display_name: u.display_name || '', phone: u.phone || '' })
    setEditSel(selectionFromRoles(u.roles))
    setPanelError('')
  }

  function openReset(u: StaffRow) {
    if (panel?.id === u.id && panel.kind === 'reset') {
      setPanel(null)
      return
    }
    setPanel({ id: u.id, kind: 'reset' })
    setResetPwd('')
    setPanelError('')
  }

  async function saveStaff(e: FormEvent, u: StaffRow) {
    e.preventDefault()
    setSuccess('')
    const selection = isSuper ? editSel : { [currentStoreId]: editSel[currentStoreId] ?? '' }
    const problem = editStaffError(edit, selection)
    setPanelError(problem)
    if (problem) return
    setBusyUser(u.id)
    try {
      await client.put(`/staff/${u.id}`, staffUpdatePayload(edit, u.status))
      await client.put(`/staff/${u.id}/roles`, { roles: rolesPayload(selection) })
      feedback(`员工 ${u.username} 的资料与角色已保存`)
      setPanel(null)
      await load()
    } catch (err) {
      setPanelError(errorMessage(err))
      await load()
    } finally {
      setBusyUser(0)
    }
  }

  async function toggleStaff(u: StaffRow) {
    const disabling = u.status === ACTIVE
    if (disabling && !window.confirm(`确定停用员工「${u.display_name}」（${u.username}）吗？停用后该员工将无法登录。`)) return
    setBusyUser(u.id)
    setSuccess('')
    try {
      await client.put(`/staff/${u.id}`, staffUpdatePayload(
        { display_name: u.display_name, phone: u.phone || '' },
        disabling ? DISABLED : ACTIVE,
      ))
      feedback(`员工 ${u.username} 已${disabling ? '停用' : '启用'}`)
      await load()
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusyUser(0)
    }
  }

  async function resetPassword(e: FormEvent, u: StaffRow) {
    e.preventDefault()
    setSuccess('')
    const problem = passwordError(resetPwd, '新密码')
    setPanelError(problem)
    if (problem) return
    setBusyUser(u.id)
    try {
      await client.post(`/staff/${u.id}/reset-password`, { password: resetPwd })
      feedback(`已重置员工 ${u.username} 的密码，账号已解锁`)
      setPanel(null)
      setResetPwd('')
      await load()
    } catch (err) {
      setPanelError(errorMessage(err))
    } finally {
      setBusyUser(0)
    }
  }

  // ---------- Stores ----------

  // The header's store switcher lists stores from the token response.
  async function afterStoreChange() {
    await tryRefresh()
    await load()
  }

  async function createStore(e: FormEvent) {
    e.preventDefault()
    setSuccess('')
    const problem = newStoreError(storeForm)
    setStoreFormError(problem)
    if (problem) return
    setCreatingStore(true)
    try {
      const { data } = await client.post('/stores', newStorePayload(storeForm))
      feedback(`门店「${data.data?.name || storeForm.name.trim()}」已新增，编码 ${data.data?.code || storeForm.code.trim()}`)
      setStoreForm(emptyStore)
      await afterStoreChange()
    } catch (err) {
      setStoreFormError(errorMessage(err))
    } finally {
      setCreatingStore(false)
    }
  }

  function openStoreEdit(s: StoreRow) {
    if (storeEditFor === s.id) {
      setStoreEditFor(0)
      return
    }
    setStoreEditFor(s.id)
    setStoreEdit({ name: s.name, phone: s.phone || '', address: s.address || '' })
    setStoreEditError('')
  }

  async function saveStore(e: FormEvent, s: StoreRow) {
    e.preventDefault()
    setSuccess('')
    const problem = storeNameError(storeEdit.name.trim())
    setStoreEditError(problem)
    if (problem) return
    setBusyStore(s.id)
    try {
      await client.put(`/stores/${s.id}`, storeUpdatePayload(storeEdit, s.status))
      feedback(`门店「${storeEdit.name.trim()}」已保存`)
      setStoreEditFor(0)
      await afterStoreChange()
    } catch (err) {
      setStoreEditError(errorMessage(err))
    } finally {
      setBusyStore(0)
    }
  }

  async function toggleStore(s: StoreRow) {
    const disabling = s.status === ACTIVE
    if (disabling && !window.confirm(`确定停用门店「${s.name}」（${s.code}）吗？停用后该门店将从所有人的门店列表中消失。`)) return
    setBusyStore(s.id)
    setSuccess('')
    try {
      await client.put(`/stores/${s.id}`, storeUpdatePayload(
        { name: s.name, phone: s.phone || '', address: s.address || '' },
        disabling ? DISABLED : ACTIVE,
      ))
      feedback(`门店「${s.name}」已${disabling ? '停用' : '启用'}`)
      await afterStoreChange()
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusyStore(0)
    }
  }

  const setStaffField = (key: keyof NewStaffForm, value: string) => setStaffForm((f) => ({ ...f, [key]: value }))
  const setStoreField = (key: keyof StoreForm, value: string) => setStoreForm((f) => ({ ...f, [key]: value }))

  return (
    <div className="space-y-5">
      <div className="toolbar">
        <span className="text-[13px] muted">
          {isSuper ? '管理本商户的门店，以及员工账号和各门店角色' : `管理${currentStoreName}的前台、服务人员和财务账号`}
        </span>
        <button className="btn btn-soft" disabled={loading} onClick={() => { setError(''); setSuccess(''); load() }}>
          <RefreshCw size={15} />
          刷新
        </button>
      </div>

      {error && <Notice kind="error">{error}</Notice>}
      {success && <Notice kind="success">{success}</Notice>}

      {/* Staff */}
      <section className="grid grid-cols-1 items-start gap-5 2xl:grid-cols-[1.7fr_1fr]" aria-label="员工">
        <div className="kpi-card min-w-0">
          <CardHeader title="员工" sub={`Staff · ${staff.length} 人`} />
          {loading && staff.length === 0 ? (
            <div className="loading">加载中...</div>
          ) : staff.length === 0 ? (
            <EmptyState>暂无可管理的员工</EmptyState>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-sm" aria-label="员工列表">
                <thead>
                  <tr className="border-b border-[var(--color-line)] text-left">
                    {['用户名', '姓名', '手机', '门店与角色', '状态', '操作'].map((h) => (
                      <th key={h} scope="col" className={`eyebrow py-2 pr-3 font-normal ${h === '操作' ? 'text-right' : ''}`}>{h}</th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {staff.map((u) => {
                    const active = u.status === ACTIVE
                    const busy = busyUser === u.id
                    const open = panel?.id === u.id ? panel.kind : null
                    return (
                      <Fragment key={u.id}>
                        <tr className="border-b border-[var(--color-line)] last:border-0 align-top">
                          <td className="num py-3 pr-3">{u.username}</td>
                          <td className="whitespace-nowrap py-3 pr-3 font-semibold">{u.display_name}</td>
                          <td className="num py-3 pr-3">{u.phone || <span className="muted">—</span>}</td>
                          <td className="py-3 pr-3">
                            <span className="flex flex-wrap gap-1.5">
                              {u.roles.length === 0 && <span className="muted">—</span>}
                              {u.roles.map((r) => {
                                // A role in a disabled store grants nothing until the store is enabled again.
                                const off = stores.some((st) => st.id === r.store_id && st.status === 2)
                                return (
                                  <span
                                    key={`${r.store_id}-${r.role}`}
                                    title={off ? '门店已停用' : undefined}
                                    className={`inline-flex whitespace-nowrap rounded-md border border-[var(--color-line)] bg-[var(--color-paper)] px-2 py-0.5 text-xs ${off ? 'muted line-through' : ''}`}
                                  >
                                    {roleChip(r)}
                                    {off && '（已停用）'}
                                  </span>
                                )
                              })}
                            </span>
                          </td>
                          <td className="py-3 pr-3">
                            <span className="flex flex-wrap gap-1.5">
                              <span className={`status-badge ${active ? 'status-done' : 'status-void'}`}>{active ? '正常' : '已停用'}</span>
                              {u.locked && <span className="status-badge status-alert">已锁定</span>}
                            </span>
                          </td>
                          <td className="py-3">
                            {/* Icon buttons keep the row narrow; the accessible name and tooltip say what they do. */}
                            <span className="flex justify-end gap-1.5 whitespace-nowrap">
                              <button
                                className="btn btn-soft btn-sm px-2"
                                disabled={busy}
                                onClick={() => openEdit(u)}
                                aria-expanded={open === 'edit'}
                                aria-label={`编辑 ${u.username}`}
                                title="编辑"
                              >
                                <Pencil size={14} />
                              </button>
                              <button
                                className={`btn btn-sm px-2 ${active ? 'btn-outline-berry' : 'btn-outline-pine'}`}
                                disabled={busy}
                                onClick={() => toggleStaff(u)}
                                aria-label={`${active ? '停用' : '启用'} ${u.username}`}
                                title={active ? '停用' : '启用'}
                              >
                                {active ? <PowerOff size={14} /> : <Power size={14} />}
                              </button>
                              <button
                                className="btn btn-soft btn-sm px-2"
                                disabled={busy}
                                onClick={() => openReset(u)}
                                aria-expanded={open === 'reset'}
                                aria-label={`重置密码 ${u.username}`}
                                title="重置密码"
                              >
                                <KeyRound size={14} />
                              </button>
                            </span>
                          </td>
                        </tr>
                        {open === 'edit' && (
                          <tr className="border-b border-[var(--color-line)] bg-[var(--color-paper)]">
                            <td colSpan={6} className="px-3 py-3">
                              <form className="space-y-3" onSubmit={(e) => saveStaff(e, u)} aria-label={`编辑员工 ${u.username}`} noValidate>
                                <div className="flex flex-wrap items-end gap-3">
                                  <label className="label w-44">姓名
                                    <input
                                      value={edit.display_name}
                                      onChange={(e) => setEdit((f) => ({ ...f, display_name: e.target.value }))}
                                      className="field"
                                      autoFocus
                                    />
                                  </label>
                                  <label className="label w-44">手机
                                    <input
                                      value={edit.phone}
                                      onChange={(e) => setEdit((f) => ({ ...f, phone: e.target.value }))}
                                      className="field num"
                                      inputMode="tel"
                                      placeholder="选填"
                                    />
                                  </label>
                                </div>
                                <RoleAssign
                                  isSuper={isSuper}
                                  stores={stores}
                                  roles={roles}
                                  selection={editSel}
                                  onChange={setEditSel}
                                  currentStoreId={currentStoreId}
                                  currentStoreName={currentStoreName}
                                />
                                <div className="flex flex-wrap gap-2">
                                  <button className="btn btn-primary btn-sm" disabled={busy}>{busy ? '保存中...' : '保存'}</button>
                                  <button type="button" className="btn btn-soft btn-sm" onClick={() => setPanel(null)}>取消</button>
                                </div>
                                {panelError && <Notice kind="error">{panelError}</Notice>}
                              </form>
                            </td>
                          </tr>
                        )}
                        {open === 'reset' && (
                          <tr className="border-b border-[var(--color-line)] bg-[var(--color-paper)]">
                            <td colSpan={6} className="px-3 py-3">
                              <form className="flex flex-wrap items-end gap-3" onSubmit={(e) => resetPassword(e, u)} aria-label={`重置员工 ${u.username} 的密码`} noValidate>
                                <label className="label w-44">新密码
                                  <input
                                    value={resetPwd}
                                    onChange={(e) => setResetPwd(e.target.value)}
                                    type="password"
                                    className="field"
                                    placeholder={`至少 ${MIN_PASSWORD_LENGTH} 位`}
                                    autoComplete="new-password"
                                    autoFocus
                                  />
                                </label>
                                <button className="btn btn-primary btn-sm" disabled={busy}>{busy ? '提交中...' : '确认重置'}</button>
                                <button type="button" className="btn btn-soft btn-sm" onClick={() => setPanel(null)}>取消</button>
                                <p className="basis-full text-xs muted">重置后账号会同时解锁。</p>
                                {panelError && <div className="basis-full"><Notice kind="error">{panelError}</Notice></div>}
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

        <form className="kpi-card space-y-3" onSubmit={createStaff} aria-label="新增员工表单" noValidate>
          <CardHeader
            title={
              <span className="flex items-center gap-2.5">
                <span className="icon-tile tone-coral h-8 w-8"><UserRoundPlus size={16} /></span>
                新增员工
              </span>
            }
            sub={isSuper ? 'New staff · 账号与各门店角色' : `New staff · ${currentStoreName}`}
          />
          <div className="form-grid">
            <label className="label">用户名
              <input value={staffForm.username} onChange={(e) => setStaffField('username', e.target.value)} className="field num" autoComplete="off" spellCheck={false} />
            </label>
            <label className="label">姓名
              <input value={staffForm.display_name} onChange={(e) => setStaffField('display_name', e.target.value)} className="field" />
            </label>
          </div>
          <p className="text-xs muted">用户名 1-64 位字母、数字、.、_ 或 -，登录时使用，商户内唯一。</p>
          <div className="form-grid">
            <label className="label">手机（选填）
              <input value={staffForm.phone} onChange={(e) => setStaffField('phone', e.target.value)} className="field num" inputMode="tel" />
            </label>
            <label className="label">初始密码
              <input
                value={staffForm.password}
                onChange={(e) => setStaffField('password', e.target.value)}
                type="password"
                className="field"
                placeholder={`至少 ${MIN_PASSWORD_LENGTH} 位`}
                autoComplete="new-password"
              />
            </label>
          </div>
          <RoleAssign
            isSuper={isSuper}
            stores={stores}
            roles={roles}
            selection={staffSel}
            onChange={setStaffSel}
            currentStoreId={currentStoreId}
            currentStoreName={currentStoreName}
          />
          {staffFormError && <Notice kind="error">{staffFormError}</Notice>}
          <button className="btn btn-primary btn-block" disabled={creatingStaff}>
            <Plus size={16} />
            {creatingStaff ? '提交中...' : '新增员工'}
          </button>
        </form>
      </section>

      {/* Stores: 商户管理员 only */}
      {isSuper && (
        <section className="grid grid-cols-1 items-start gap-5 2xl:grid-cols-[1.7fr_1fr]" aria-label="门店">
          <div className="kpi-card min-w-0">
            <CardHeader title="门店" sub={`Stores · ${stores.length} 家`} />
            {loading && stores.length === 0 ? (
              <div className="loading">加载中...</div>
            ) : stores.length === 0 ? (
              <EmptyState>暂无门店</EmptyState>
            ) : (
              <div className="overflow-x-auto">
                <table className="w-full text-sm" aria-label="门店列表">
                  <thead>
                    <tr className="border-b border-[var(--color-line)] text-left">
                      {['编码', '名称', '电话', '地址', '员工数', '状态', '操作'].map((h) => (
                        <th key={h} scope="col" className={`eyebrow py-2 pr-3 font-normal ${h === '操作' ? 'text-right' : ''}`}>{h}</th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {stores.map((s) => {
                      const active = s.status === ACTIVE
                      const busy = busyStore === s.id
                      return (
                        <Fragment key={s.id}>
                          <tr className="border-b border-[var(--color-line)] last:border-0">
                            <td className="num py-3 pr-3">{s.code}</td>
                            <td className="py-3 pr-3 font-semibold">
                              {s.name}
                              {s.id === currentStoreId && <span className="ml-2 text-xs muted">当前</span>}
                            </td>
                            <td className="num py-3 pr-3">{s.phone || <span className="muted">—</span>}</td>
                            <td className="py-3 pr-3">{s.address || <span className="muted">—</span>}</td>
                            <td className="num py-3 pr-3">{s.staff_count}</td>
                            <td className="py-3 pr-3">
                              <span className={`status-badge ${active ? 'status-done' : 'status-void'}`}>{active ? '营业' : '停用'}</span>
                            </td>
                            <td className="py-3">
                              <span className="flex justify-end gap-2 whitespace-nowrap">
                                <button
                                  className="btn btn-soft btn-sm"
                                  disabled={busy}
                                  onClick={() => openStoreEdit(s)}
                                  aria-expanded={storeEditFor === s.id}
                                  aria-label={`编辑 ${s.name}`}
                                >
                                  <Pencil size={13} />
                                  编辑
                                </button>
                                <button
                                  className={`btn btn-sm ${active ? 'btn-outline-berry' : 'btn-outline-pine'}`}
                                  disabled={busy}
                                  onClick={() => toggleStore(s)}
                                  aria-label={`${active ? '停用' : '启用'} ${s.name}`}
                                >
                                  {active ? <PowerOff size={13} /> : <Power size={13} />}
                                  {active ? '停用' : '启用'}
                                </button>
                              </span>
                            </td>
                          </tr>
                          {storeEditFor === s.id && (
                            <tr className="border-b border-[var(--color-line)] bg-[var(--color-paper)]">
                              <td colSpan={7} className="px-3 py-3">
                                <form className="flex flex-wrap items-end gap-3" onSubmit={(e) => saveStore(e, s)} aria-label={`编辑门店 ${s.name}`} noValidate>
                                  <label className="label w-44">门店名称
                                    <input
                                      value={storeEdit.name}
                                      onChange={(e) => setStoreEdit((f) => ({ ...f, name: e.target.value }))}
                                      className="field"
                                      autoFocus
                                    />
                                  </label>
                                  <label className="label w-44">电话
                                    <input
                                      value={storeEdit.phone}
                                      onChange={(e) => setStoreEdit((f) => ({ ...f, phone: e.target.value }))}
                                      className="field num"
                                      inputMode="tel"
                                      placeholder="选填"
                                    />
                                  </label>
                                  <label className="label min-w-56 flex-1">地址
                                    <input
                                      value={storeEdit.address}
                                      onChange={(e) => setStoreEdit((f) => ({ ...f, address: e.target.value }))}
                                      className="field"
                                      placeholder="选填"
                                    />
                                  </label>
                                  <button className="btn btn-primary btn-sm" disabled={busy}>{busy ? '保存中...' : '保存'}</button>
                                  <button type="button" className="btn btn-soft btn-sm" onClick={() => setStoreEditFor(0)}>取消</button>
                                  {storeEditError && <div className="basis-full"><Notice kind="error">{storeEditError}</Notice></div>}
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

          <form className="kpi-card space-y-3" onSubmit={createStore} aria-label="新增门店表单" noValidate>
            <CardHeader
              title={
                <span className="flex items-center gap-2.5">
                  <span className="icon-tile tone-pine h-8 w-8"><Building2 size={16} /></span>
                  新增门店
                </span>
              }
              sub="New store · 默认房型与门店设置"
            />
            <div className="form-grid">
              <label className="label">门店编码
                <input value={storeForm.code} onChange={(e) => setStoreField('code', e.target.value)} className="field num" placeholder="如 SH-02" autoComplete="off" spellCheck={false} />
              </label>
              <label className="label">门店名称
                <input value={storeForm.name} onChange={(e) => setStoreField('name', e.target.value)} className="field" placeholder="如 徐汇店" />
              </label>
            </div>
            <p className="text-xs muted">门店编码 1-32 位字母、数字、- 或 _，新增后不可修改。</p>
            <label className="label">电话（选填）
              <input value={storeForm.phone} onChange={(e) => setStoreField('phone', e.target.value)} className="field num" inputMode="tel" />
            </label>
            <label className="label">地址（选填）
              <input value={storeForm.address} onChange={(e) => setStoreField('address', e.target.value)} className="field" />
            </label>
            <p className="text-xs muted">新门店会建好默认房型和门店设置，所有商户管理员自动获得该门店的管理员身份。</p>
            {storeFormError && <Notice kind="error">{storeFormError}</Notice>}
            <button className="btn btn-primary btn-block" disabled={creatingStore}>
              <Plus size={16} />
              {creatingStore ? '提交中...' : '新增门店'}
            </button>
          </form>
        </section>
      )}
    </div>
  )
}

/**
 * Role pickers: one select per store (with 不授权) for 商户管理员, or a
 * single select for the current store for 店长.
 */
function RoleAssign({ isSuper, stores, roles, selection, onChange, currentStoreId, currentStoreName }: {
  isSuper: boolean
  stores: StoreRow[]
  roles: RoleOption[]
  selection: RoleSelection
  onChange: (next: RoleSelection) => void
  currentStoreId: number
  currentStoreName: string
}) {
  const pick = (storeId: number, role: string) => onChange({ ...selection, [storeId]: role })

  if (!isSuper) {
    return (
      <label className="label">角色（{currentStoreName}）
        <select
          value={selection[currentStoreId] ?? ''}
          onChange={(e) => pick(currentStoreId, e.target.value)}
          className="field"
          aria-label={`${currentStoreName} 角色`}
        >
          <option value="" disabled>请选择角色</option>
          {roles.map((r) => <option key={r.code} value={r.code}>{r.name}</option>)}
        </select>
      </label>
    )
  }

  const shown = roleStores(stores, selection)
  return (
    <fieldset className="space-y-2">
      <legend className="label mb-1">门店与角色</legend>
      {shown.length === 0 && <p className="text-xs muted">暂无可授权的门店</p>}
      {shown.map((s) => (
        <div key={s.id} className="flex items-center justify-between gap-3">
          <span className="min-w-0 truncate text-sm">
            {s.name}
            {s.status !== ACTIVE && <span className="ml-1.5 text-xs muted">已停用</span>}
          </span>
          <select
            value={selection[s.id] ?? ''}
            onChange={(e) => pick(s.id, e.target.value)}
            className="field w-40"
            aria-label={`${s.name} 角色`}
          >
            <option value="">不授权</option>
            {roles.map((r) => <option key={r.code} value={r.code}>{r.name}</option>)}
          </select>
        </div>
      ))}
    </fieldset>
  )
}
