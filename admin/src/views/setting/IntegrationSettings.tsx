import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { KeyRound, MessageSquareText, MessagesSquare, Save, Smartphone, type LucideIcon } from 'lucide-react'
import client from '../../api/client'
import { CardHeader, Notice } from '../../components/ui'
import { errorMessage } from '../../lib/http'
import { formatStoreDateTime } from '../../lib/storeTime'
import {
  callbackURL, emptyIntegrationForm, integrationConfigured, integrationForm, integrationKinds, integrationPayload,
  messageCodes, messagePlaceholders, secretPlaceholder, templateError,
  type Integration, type IntegrationForm, type IntegrationKind,
} from '../../lib/tenant'
import { useAuthStore } from '../../stores/auth'
import s from './SettingView.module.css'

type KindForm = IntegrationForm

interface KindState {
  item?: Integration
  form: KindForm
  saving: boolean
  error: string
  success: string
}


const icons: Record<IntegrationKind, { icon: LucideIcon; tone: string }> = {
  wechat_mini: { icon: Smartphone, tone: 'pine' },
  wechat_mp: { icon: MessagesSquare, tone: 'sky' },
  sms: { icon: MessageSquareText, tone: 'honey' },
}

// The save buttons name their kind so each is unique on the page.
const saveLabels: Record<IntegrationKind, string> = {
  wechat_mini: '保存小程序配置',
  wechat_mp: '保存公众号配置',
  sms: '保存短信配置',
}

const formFromItem = (item: Integration): KindForm => integrationForm(item)

// What each WeChat app sends, shown above its templates.
const templateHelp: Partial<Record<IntegrationKind, string>> = {
  wechat_mp: '关注了公众号的顾客收到公众号模板消息，点开进入小程序消息页。需与小程序绑定同一微信开放平台账号（用 UnionID 对应顾客），并在下方填写服务器配置。',
  wechat_mini: '没关注公众号的顾客，在小程序里授权过订阅的，收到小程序订阅消息（每次授权可发一条）。',
}

function initialState(): Record<IntegrationKind, KindState> {
  const state = {} as Record<IntegrationKind, KindState>
  for (const { kind } of integrationKinds) state[kind] = { form: emptyIntegrationForm(), saving: false, error: '', success: '' }
  return state
}

/** Third-party credentials of the merchant: WeChat mini program, official account and SMS. */
export default function IntegrationSettings() {
  const [kinds, setKinds] = useState(initialState)
  const [loading, setLoading] = useState(false)
  const [loadError, setLoadError] = useState('')

  const patch = (kind: IntegrationKind, change: Partial<KindState>) =>
    setKinds((all) => ({ ...all, [kind]: { ...all[kind], ...change } }))
  const setField = (kind: IntegrationKind, key: 'app_id' | 'secret' | 'provider' | 'sign' | 'token', value: string) =>
    setKinds((all) => ({ ...all, [kind]: { ...all[kind], form: { ...all[kind].form, [key]: value } } }))
  const setTemplate = (kind: IntegrationKind, code: string, key: 'id' | 'data', value: string) =>
    setKinds((all) => {
      const form = all[kind].form
      const templates = { ...form.templates, [code]: { ...form.templates[code], [key]: value } }
      return { ...all, [kind]: { ...all[kind], form: { ...form, templates } } }
    })
  const tenantCode = useAuthStore((st) => st.tenant?.code || '')

  const applyItem = (item: Integration) =>
    setKinds((all) => all[item.kind] ? ({ ...all, [item.kind]: { ...all[item.kind], item, form: formFromItem(item) } }) : all)

  const load = useCallback(async () => {
    setLoading(true)
    setLoadError('')
    try {
      const { data } = await client.get('/integrations')
      const items: Integration[] = Array.isArray(data.data) ? data.data : []
      items.forEach(applyItem)
    } catch (err) {
      setLoadError(errorMessage(err))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    load()
  }, [load])

  async function save(e: FormEvent, kind: IntegrationKind, idLabel: string) {
    e.preventDefault()
    const { form } = kinds[kind]
    if (!form.app_id.trim()) {
      patch(kind, { error: `请输入 ${idLabel}`, success: '' })
      return
    }
    const tplError = kind === 'sms' ? '' : templateError(form)
    if (tplError) {
      patch(kind, { error: tplError, success: '' })
      return
    }
    patch(kind, { saving: true, error: '', success: '' })
    try {
      const { data } = await client.put(`/integrations/${kind}`, integrationPayload(kind, form))
      if (data.data?.kind === kind) {
        applyItem(data.data)
      } else {
        // Not the saved view: read this kind back from the list.
        const { data: list } = await client.get('/integrations')
        const item = (Array.isArray(list.data) ? list.data : []).find((i: Integration) => i.kind === kind)
        if (item) applyItem(item)
      }
      patch(kind, { saving: false, success: '已保存' })
    } catch (err) {
      patch(kind, { saving: false, error: errorMessage(err) })
    }
  }

  return (
    <section className="space-y-4" aria-labelledby="integration-heading">
      <div className="toolbar">
        <div>
          <h3 id="integration-heading" className="font-serif text-lg font-semibold text-[var(--color-ink)]">第三方配置</h3>
          <span className="eyebrow">Integrations · 商户级 · 密钥只写不读</span>
        </div>
        <span className="text-[13px] muted">对本商户的所有门店生效；已保存的密钥不会显示。</span>
      </div>

      {loadError && <Notice kind="error">{loadError}</Notice>}

      <div className={s.integrationGrid}>
        {integrationKinds.map(({ kind, title, sub, idLabel, secretLabel }) => {
          const { item, form, saving, error, success } = kinds[kind]
          const configured = integrationConfigured(item)
          const { icon: Icon, tone } = icons[kind]
          return (
            <form key={kind} className={`kpi-card ${s.settingSection}`} onSubmit={(e) => save(e, kind, idLabel)} aria-label={`${title}配置`}>
              <CardHeader
                title={
                  <span className="flex items-center gap-2.5">
                    <span className={`icon-tile tone-${tone} h-8 w-8`}><Icon size={16} /></span>
                    {title}
                  </span>
                }
                sub={sub}
                right={<span className={`status-badge ${configured ? 'status-done' : 'status-void'}`}>{configured ? '已配置' : '未配置'}</span>}
              />
              <label className="label">{idLabel}
                <input
                  value={form.app_id}
                  onChange={(e) => setField(kind, 'app_id', e.target.value)}
                  className="field num"
                  aria-label={`${title} ${idLabel}`}
                  autoComplete="off"
                  spellCheck={false}
                />
              </label>
              <label className="label">{secretLabel}
                <span className="relative">
                  <KeyRound size={15} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-[var(--color-ink-faint)]" />
                  <input
                    value={form.secret}
                    onChange={(e) => setField(kind, 'secret', e.target.value)}
                    type="password"
                    className="field pl-9"
                    placeholder={secretPlaceholder(!!item?.secret_set, secretLabel)}
                    aria-label={`${title} ${secretLabel}`}
                    autoComplete="new-password"
                  />
                </span>
              </label>
              {kind === 'sms' && (
                <div className={`${s.fieldGrid} ${s.two}`}>
                  <label className="label">服务商
                    <input value={form.provider} onChange={(e) => setField(kind, 'provider', e.target.value)} className="field" placeholder="如 aliyun" aria-label="短信服务商" />
                  </label>
                  <label className="label">短信签名
                    <input value={form.sign} onChange={(e) => setField(kind, 'sign', e.target.value)} className="field" placeholder="如 爪迹宠物" aria-label="短信签名" />
                  </label>
                </div>
              )}
              {kind === 'wechat_mp' && (
                <div className={s.fieldGrid}>
                  <label className="label">服务器令牌 Token
                    <input
                      value={form.token}
                      onChange={(e) => setField(kind, 'token', e.target.value)}
                      className="field num"
                      placeholder="与公众号后台填写的一致"
                      aria-label="公众号服务器令牌"
                      autoComplete="off"
                      spellCheck={false}
                    />
                  </label>
                  <label className="label">服务器地址 URL
                    <input
                      readOnly
                      value={tenantCode ? callbackURL(window.location.origin, tenantCode) : ''}
                      className="field num"
                      aria-label="公众号服务器地址"
                      onFocus={(e) => e.currentTarget.select()}
                    />
                  </label>
                  <span className="text-xs muted">
                    在公众号后台「设置与开发 → 基本配置 → 服务器配置」填写上面的地址和令牌，消息加解密方式选「明文模式」或「兼容模式」。
                  </span>
                </div>
              )}
              {(kind === 'wechat_mp' || kind === 'wechat_mini') && (
                <details className={s.templates}>
                  <summary>消息模板 · {messageCodes.filter(({ code }) => form.templates[code].id.trim()).length}/{messageCodes.length} 已配置</summary>
                  <p className="text-xs muted">{templateHelp[kind]} 字段对应每行一个，如 <code>thing1={'{petName}'}</code>；可用 {messagePlaceholders.join(' ')}。</p>
                  {messageCodes.map(({ code, label }) => (
                    <div key={code} className={`${s.fieldGrid} ${s.templateRow}`}>
                      <label className="label">{label} · 模板 ID
                        <input
                          value={form.templates[code].id}
                          onChange={(e) => setTemplate(kind, code, 'id', e.target.value)}
                          className="field num"
                          aria-label={`${title} ${label}模板 ID`}
                          autoComplete="off"
                          spellCheck={false}
                        />
                      </label>
                      <label className="label">{label} · 字段对应
                        <textarea
                          value={form.templates[code].data}
                          onChange={(e) => setTemplate(kind, code, 'data', e.target.value)}
                          className="field num"
                          rows={2}
                          placeholder={'thing1={petName}\ntime2={time}'}
                          aria-label={`${title} ${label}字段对应`}
                          spellCheck={false}
                        />
                      </label>
                    </div>
                  ))}
                </details>
              )}
              {error && <Notice kind="error">{error}</Notice>}
              {success && <Notice kind="success">{success}</Notice>}
              <div className="mt-auto flex items-center justify-between gap-3">
                <span className="text-xs muted">{item?.updated_at ? `更新于 ${formatStoreDateTime(item.updated_at)}` : '尚未保存'}</span>
                <button className="btn btn-primary btn-sm" disabled={loading || saving}>
                  <Save size={14} />
                  {saving ? '保存中...' : saveLabels[kind]}
                </button>
              </div>
            </form>
          )
        })}
      </div>
    </section>
  )
}
