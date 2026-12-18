// Helpers for merchants (tenants): codes, roles, third-party settings and
// the platform console's forms.

/** A merchant code: 2-32 lowercase letters, digits, '-' or '_'. */
const TENANT_CODE_RE = /^[a-z0-9_-]{2,32}$/

export const MIN_PASSWORD_LENGTH = 8

/** A merchant code as typed at login, trimmed and lower-cased ('' means the default merchant). */
export function normalizeTenantCode(value: string) {
  return value.trim().toLowerCase()
}

/** Why a merchant code is not valid, or '' if it is. */
export function tenantCodeError(code: string) {
  if (!code) return '请输入商户编码'
  if (!TENANT_CODE_RE.test(code)) return '商户编码须为 2-32 位小写字母、数字、- 或 _'
  return ''
}

/** Why a new password is too weak, or '' if it is long enough. */
export function passwordError(password: string, label = '密码') {
  return [...password].length >= MIN_PASSWORD_LENGTH ? '' : `${label}至少 ${MIN_PASSWORD_LENGTH} 位`
}

const roleLabels: Record<string, string> = {
  super_admin: '商户管理员', store_manager: '店长', front_desk: '前台', staff: '服务人员', finance: '财务',
}

/** A role code as staff read it, e.g. super_admin → 商户管理员. */
export function roleLabel(role: string) {
  return roleLabels[role] || role
}

// ---------- Third-party settings ----------

export type IntegrationKind = 'wechat_mini' | 'wechat_mp' | 'sms'

export interface Integration {
  kind: IntegrationKind
  app_id: string
  secret_set: boolean
  extra: Record<string, string>
  updated_at: string | null
}

export const integrationKinds: { kind: IntegrationKind; title: string; sub: string; idLabel: string; secretLabel: string }[] = [
  { kind: 'wechat_mini', title: '微信小程序', sub: 'WeChat Mini Program', idLabel: 'AppID', secretLabel: 'AppSecret' },
  { kind: 'wechat_mp', title: '微信公众号', sub: 'WeChat Official Account', idLabel: 'AppID', secretLabel: 'AppSecret' },
  { kind: 'sms', title: '短信', sub: 'SMS', idLabel: 'AccessKey ID', secretLabel: 'AccessKey Secret' },
]

/** Configured means both the id and a stored secret are present. */
export function integrationConfigured(item: Pick<Integration, 'app_id' | 'secret_set'> | undefined) {
  return !!item && item.app_id.trim() !== '' && item.secret_set
}

/** Placeholder of a write-only secret field. */
export function secretPlaceholder(secretSet: boolean, secretLabel: string) {
  return secretSet ? '已设置，留空则不修改' : `请输入 ${secretLabel}`
}

/** The PUT body for one kind: the secret only when typed (empty keeps the stored one). */
export function integrationPayload(kind: IntegrationKind, form: { app_id: string; secret: string; provider: string; sign: string }) {
  const body: { app_id: string; secret?: string; extra?: Record<string, string> } = { app_id: form.app_id.trim() }
  if (form.secret !== '') body.secret = form.secret
  if (kind === 'sms') body.extra = { provider: form.provider.trim(), sign: form.sign.trim() }
  return body
}

// ---------- Platform console ----------

export interface NewTenantForm {
  code: string
  name: string
  store_name: string
  admin_username: string
  admin_display_name: string
  admin_password: string
}

/** The first problem with a new-merchant form, or '' if it can be sent. */
export function newTenantError(form: NewTenantForm) {
  const problems = [
    tenantCodeError(form.code.trim()),
    form.name.trim() ? '' : '请输入商户名称',
    form.store_name.trim() ? '' : '请输入首个门店名称',
    form.admin_username.trim() ? '' : '请输入管理员用户名',
    passwordError(form.admin_password, '管理员密码'),
  ]
  return problems.find(Boolean) || ''
}

/** The POST body for a new merchant; the display name only when given. */
export function newTenantPayload(form: NewTenantForm) {
  const body: Record<string, string> = {
    code: form.code.trim(),
    name: form.name.trim(),
    store_name: form.store_name.trim(),
    admin_username: form.admin_username.trim(),
    admin_password: form.admin_password,
  }
  if (form.admin_display_name.trim()) body.admin_display_name = form.admin_display_name.trim()
  return body
}

/** The first problem with a reset-password form, or ''. */
export function resetPasswordError(form: { username: string; password: string }) {
  if (!form.username.trim()) return '请输入用户名'
  return passwordError(form.password, '新密码')
}
