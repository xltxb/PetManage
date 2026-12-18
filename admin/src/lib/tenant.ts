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

/** The notifications a WeChat template can carry, in display order. */
export const messageCodes: { code: string; label: string }[] = [
  { code: 'appointment_confirmed', label: '预约成功' },
  { code: 'visit_reminder', label: '到店提醒' },
  { code: 'vaccine_due', label: '疫苗到期' },
]

/** Placeholders a template field value may use. */
export const messagePlaceholders = ['{petName}', '{storeName}', '{serviceName}', '{time}', '{vaccineName}', '{dueDate}']

/** A message template: its ID and field lines ("thing1={petName}"). */
export interface TemplateForm {
  id: string
  data: string
}

export interface IntegrationForm {
  app_id: string
  secret: string
  provider: string
  sign: string
  /** The official account's server token (wechat_mp). */
  token: string
  templates: Record<string, TemplateForm>
}

export function emptyIntegrationForm(): IntegrationForm {
  const templates: Record<string, TemplateForm> = {}
  for (const { code } of messageCodes) templates[code] = { id: '', data: '' }
  return { app_id: '', secret: '', provider: '', sign: '', token: '', templates }
}

/** The editable fields of a saved item; the secret is write-only and always starts empty. */
export function integrationForm(item: Pick<Integration, 'app_id' | 'extra'>): IntegrationForm {
  const extra = item.extra || {}
  const form = emptyIntegrationForm()
  form.app_id = item.app_id || ''
  form.provider = extra.provider || ''
  form.sign = extra.sign || ''
  form.token = extra.server_token || ''
  for (const { code } of messageCodes) {
    form.templates[code] = { id: extra[`tpl.${code}`] || '', data: (extra[`data.${code}`] || '').replace(/;/g, '\n') }
  }
  return form
}

/** Template field lines must read "field=value". Returns the first problem, or ''. */
export function templateError(form: IntegrationForm) {
  for (const { code, label } of messageCodes) {
    const t = form.templates[code]
    const lines = t.data.split('\n').map((l) => l.trim()).filter(Boolean)
    if (t.id.trim() && lines.length === 0) return `${label}：填了模板 ID，请填写字段对应`
    if (!t.id.trim() && lines.length > 0) return `${label}：请填写模板 ID`
    const bad = lines.find((l) => !/^[A-Za-z_][A-Za-z0-9_]*\s*=/.test(l))
    if (bad) return `${label}：「${bad}」应为 字段名=内容，如 thing1={petName}`
  }
  return ''
}

/** The PUT body for one kind: the secret only when typed (empty keeps the stored one). */
export function integrationPayload(kind: IntegrationKind, form: Omit<IntegrationForm, 'token' | 'templates'> & Partial<Pick<IntegrationForm, 'token' | 'templates'>>) {
  const body: { app_id: string; secret?: string; extra?: Record<string, string> } = { app_id: form.app_id.trim() }
  if (form.secret !== '') body.secret = form.secret
  if (kind === 'sms') body.extra = { provider: form.provider.trim(), sign: form.sign.trim() }
  if (kind === 'wechat_mini' || kind === 'wechat_mp') {
    // The whole extra is replaced on save, so send every setting.
    const extra: Record<string, string> = {}
    if (kind === 'wechat_mp' && form.token?.trim()) extra.server_token = form.token.trim()
    for (const { code } of messageCodes) {
      const t = form.templates?.[code]
      if (!t || !t.id.trim()) continue
      extra[`tpl.${code}`] = t.id.trim()
      extra[`data.${code}`] = t.data.split('\n').map((l) => l.trim()).filter(Boolean).join('\n')
    }
    body.extra = extra
  }
  return body
}

/** Where the official account's server configuration must point. */
export function callbackURL(origin: string, tenantCode: string) {
  return `${origin.replace(/\/+$/, '')}/api/v1/wechat-mp/${encodeURIComponent(tenantCode)}/events`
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
