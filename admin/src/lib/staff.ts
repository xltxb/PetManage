// Helpers for the 门店与员工 page: who may open it, form checks and the
// request bodies for stores and staff.

import { passwordError } from './tenant.ts'

export const ACTIVE = 1
export const DISABLED = 2

/** Roles that may open the 门店与员工 page. */
export const STAFF_MANAGER_ROLES = ['super_admin', 'store_manager']

/** Whether a role may manage staff (and so see the page). */
export function canManageStaff(role: string) {
  return STAFF_MANAGER_ROLES.includes(role)
}

/** Whether a role may manage stores (only 商户管理员). */
export function canManageStores(role: string) {
  return role === 'super_admin'
}

// ---------- Stores ----------

export interface StoreRow {
  id: number
  code: string
  name: string
  phone: string | null
  address: string | null
  status: number
  staff_count: number
  created_at: string
}

export interface StoreForm {
  code: string
  name: string
  phone: string
  address: string
}

/** A store code: 1-32 letters, digits, '-' or '_'. */
const STORE_CODE_RE = /^[A-Za-z0-9_-]{1,32}$/

/** Why a store code is not valid, or '' if it is. */
export function storeCodeError(code: string) {
  if (!code) return '请输入门店编码'
  if (!STORE_CODE_RE.test(code)) return '门店编码须为 1-32 位字母、数字、- 或 _'
  return ''
}

/** Why a store name is not valid, or ''. */
export function storeNameError(name: string) {
  if (!name) return '请输入门店名称'
  if ([...name].length > 64) return '门店名称不能超过 64 个字'
  return ''
}

/** The first problem with a new-store form, or ''. */
export function newStoreError(form: StoreForm) {
  return storeCodeError(form.code.trim()) || storeNameError(form.name.trim())
}

/** The POST /stores body; phone and address only when given. */
export function newStorePayload(form: StoreForm) {
  const body: { code: string; name: string; phone?: string; address?: string } = {
    code: form.code.trim(),
    name: form.name.trim(),
  }
  if (form.phone.trim()) body.phone = form.phone.trim()
  if (form.address.trim()) body.address = form.address.trim()
  return body
}

/** The PUT /stores/:id body; empty phone/address are sent as '' so they can be cleared. */
export function storeUpdatePayload(form: Pick<StoreForm, 'name' | 'phone' | 'address'>, status: number) {
  return { name: form.name.trim(), phone: form.phone.trim(), address: form.address.trim(), status }
}

// ---------- Staff ----------

export interface RoleOption {
  code: string
  name: string
}

export interface StaffRole {
  store_id: number
  store_name: string
  role: string
  role_name: string
}

export interface StaffRow {
  id: number
  username: string
  display_name: string
  phone: string | null
  status: number
  locked: boolean
  roles: StaffRole[]
}

export interface NewStaffForm {
  username: string
  display_name: string
  phone: string
  password: string
}

/** The role picked per store id; '' means 不授权. */
export type RoleSelection = Record<number, string>

/** A username: 1-64 letters, digits, '.', '_' or '-'. */
const USERNAME_RE = /^[A-Za-z0-9._-]{1,64}$/

/** Why a username is not valid, or ''. */
export function usernameError(username: string) {
  if (!username) return '请输入用户名'
  if (!USERNAME_RE.test(username)) return '用户名须为 1-64 位字母、数字、.、_ 或 -'
  return ''
}

/** The roles body from the per-store selects: picked stores only, in store order. */
export function rolesPayload(selection: RoleSelection) {
  return Object.entries(selection)
    .filter(([, role]) => role !== '')
    .map(([storeId, role]) => ({ store_id: Number(storeId), role }))
    .sort((a, b) => a.store_id - b.store_id)
}

/** A user's current roles as per-store selections. */
export function selectionFromRoles(roles: Pick<StaffRole, 'store_id' | 'role'>[]): RoleSelection {
  const selection: RoleSelection = {}
  for (const r of roles) selection[r.store_id] = r.role
  return selection
}

/** The first problem with a new-staff form and its role selection, or ''. */
export function newStaffError(form: NewStaffForm, selection: RoleSelection) {
  return (
    usernameError(form.username.trim()) ||
    (form.display_name.trim() ? '' : '请输入姓名') ||
    passwordError(form.password, '初始密码') ||
    (rolesPayload(selection).length ? '' : '请至少为一个门店分配角色')
  )
}

/** The POST /staff body; phone only when given. */
export function newStaffPayload(form: NewStaffForm, selection: RoleSelection) {
  const body: { username: string; display_name: string; phone?: string; password: string; roles: { store_id: number; role: string }[] } = {
    username: form.username.trim(),
    display_name: form.display_name.trim(),
    password: form.password,
    roles: rolesPayload(selection),
  }
  if (form.phone.trim()) body.phone = form.phone.trim()
  return body
}

/** The PUT /staff/:id body; an empty phone is sent as '' so it can be cleared. */
export function staffUpdatePayload(form: { display_name: string; phone: string }, status: number) {
  return { display_name: form.display_name.trim(), phone: form.phone.trim(), status }
}

/** The first problem with an edit-staff form, or ''. */
export function editStaffError(form: { display_name: string }, selection: RoleSelection) {
  if (!form.display_name.trim()) return '请输入姓名'
  if (!rolesPayload(selection).length) return '请至少为一个门店分配角色'
  return ''
}

/**
 * Stores shown as role rows for a user: the active stores, plus any store
 * the user already holds a role in (so saving does not drop it silently).
 */
export function roleStores<T extends Pick<StoreRow, 'id' | 'status'>>(stores: T[], selection: RoleSelection = {}) {
  return stores.filter((s) => s.status === ACTIVE || (selection[s.id] ?? '') !== '')
}

/** A role chip such as "旗舰店 · 前台". */
export function roleChip(r: Pick<StaffRole, 'store_name' | 'role_name'>) {
  return `${r.store_name} · ${r.role_name}`
}
