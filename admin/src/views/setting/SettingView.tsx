import { useCallback, useEffect, useState, type ReactNode } from 'react'
import { Clock, Gift, House, RefreshCw, Save, ToggleRight, type LucideIcon } from 'lucide-react'
import client from '../../api/client'
import { CardHeader, Notice } from '../../components/ui'
import { errorMessage, idem } from '../../lib/http'
import IntegrationSettings from './IntegrationSettings'
import s from './SettingView.module.css'

type SettingsResponse = Record<string, unknown>

interface SettingForm {
  smsEnabled: boolean
  wechatEnabled: boolean
  onlineBookingEnabled: boolean
  businessOpen: string
  businessClose: string
  checkoutRound: 'ceil' | 'floor' | 'round'
  minNights: number
  applyMemberDiscount: boolean
  cancelDeadlineHours: number
  visitReminderHours: number
  vaccineRemindDays: number
  allowNegativeInventory: boolean
  allowMemberDowngrade: boolean
  churnDays: number
  pointsPerYuan: number
  pointsByTierRate: boolean
  rechargeEarnPoints: boolean
}

const defaultForm: SettingForm = {
  smsEnabled: false,
  wechatEnabled: false,
  onlineBookingEnabled: true,
  businessOpen: '09:00',
  businessClose: '21:00',
  checkoutRound: 'ceil',
  minNights: 1,
  applyMemberDiscount: false,
  cancelDeadlineHours: 2,
  visitReminderHours: 24,
  vaccineRemindDays: 7,
  allowNegativeInventory: false,
  allowMemberDowngrade: false,
  churnDays: 30,
  pointsPerYuan: 1,
  pointsByTierRate: true,
  rechargeEarnPoints: false,
}

function boolValue(value: unknown, fallback: boolean) {
  return typeof value === 'boolean' ? value : fallback
}

function numberValue(value: unknown, fallback: number) {
  return typeof value === 'number' && Number.isFinite(value) ? value : fallback
}

function objectValue(value: unknown) {
  return value && typeof value === 'object' && !Array.isArray(value) ? (value as Record<string, unknown>) : {}
}

function formFromSettings(settings: SettingsResponse): SettingForm {
  const hours = objectValue(settings['store.business_hours'])
  const checkout = objectValue(settings['boarding.checkout_rule'])
  const points = objectValue(settings['points.rule'])
  return {
    smsEnabled: boolValue(settings['feature.sms_enabled'], false),
    wechatEnabled: boolValue(settings['feature.wechat_enabled'], false),
    onlineBookingEnabled: boolValue(settings['feature.online_booking_enabled'], true),
    businessOpen: typeof hours.open === 'string' ? hours.open : '09:00',
    businessClose: typeof hours.close === 'string' ? hours.close : '21:00',
    checkoutRound: checkout.round === 'floor' || checkout.round === 'round' ? checkout.round : 'ceil',
    minNights: numberValue(checkout.min_nights, 1),
    applyMemberDiscount: boolValue(checkout.apply_member_discount, false),
    cancelDeadlineHours: numberValue(settings['appointment.cancel_deadline_hours'], 2),
    visitReminderHours: numberValue(settings['appointment.visit_reminder_hours'], 24),
    vaccineRemindDays: numberValue(settings['pet.vaccine_remind_days'], 7),
    allowNegativeInventory: boolValue(settings['inventory.allow_negative'], false),
    allowMemberDowngrade: boolValue(settings['member.allow_downgrade'], false),
    churnDays: numberValue(settings['member.churn_days'], 30),
    pointsPerYuan: numberValue(points.per_yuan, 1),
    pointsByTierRate: boolValue(points.by_tier_rate, true),
    rechargeEarnPoints: boolValue(points.recharge_earn, false),
  }
}

function settingsPayload(form: SettingForm) {
  return {
    'feature.sms_enabled': form.smsEnabled,
    'feature.wechat_enabled': form.wechatEnabled,
    'feature.online_booking_enabled': form.onlineBookingEnabled,
    'store.business_hours': { open: form.businessOpen, close: form.businessClose },
    'boarding.checkout_rule': {
      round: form.checkoutRound,
      min_nights: form.minNights,
      apply_member_discount: form.applyMemberDiscount,
    },
    'appointment.cancel_deadline_hours': form.cancelDeadlineHours,
    'appointment.visit_reminder_hours': form.visitReminderHours,
    'pet.vaccine_remind_days': form.vaccineRemindDays,
    'inventory.allow_negative': form.allowNegativeInventory,
    'member.allow_downgrade': form.allowMemberDowngrade,
    'member.churn_days': form.churnDays,
    'points.rule': {
      per_yuan: form.pointsPerYuan,
      by_tier_rate: form.pointsByTierRate,
      recharge_earn: form.rechargeEarnPoints,
    },
  }
}

function isWholeNumber(value: number) {
  return Number.isFinite(value) && Math.trunc(value) === value
}

function validateIntegerRange(label: string, value: number, min: number, max: number) {
  if (!isWholeNumber(value) || value < min || value > max) {
    return `${label}必须是 ${min}-${max} 的整数`
  }
  return ''
}

function validateForm(form: SettingForm) {
  const problems = [
    form.businessOpen && form.businessClose ? '' : '营业时间不能为空',
    form.businessOpen === form.businessClose ? '开门时间和打烊时间不能相同' : '',
    validateIntegerRange('最少计费晚数', form.minNights, 1, 365),
    validateIntegerRange('取消截止小时', form.cancelDeadlineHours, 0, 720),
    validateIntegerRange('到店提醒提前小时', form.visitReminderHours, 0, 720),
    validateIntegerRange('疫苗提醒天数', form.vaccineRemindDays, 1, 3650),
    validateIntegerRange('沉默会员天数', form.churnDays, 1, 3650),
    Number.isFinite(form.pointsPerYuan) && form.pointsPerYuan >= 0 && form.pointsPerYuan <= 100
      ? ''
      : '每元积分必须是 0-100 的数字',
  ].filter(Boolean)
  return problems[0] || ''
}

/** A number input's value as a number; empty becomes NaN, which validateForm rejects. */
function toNumber(value: string) {
  return value === '' ? NaN : Number(value)
}

/** Shows NaN (an emptied number input) as an empty field. */
function numberField(value: number) {
  return Number.isNaN(value) ? '' : value
}

function SectionTitle({ icon: Icon, tone, children }: { icon: LucideIcon; tone: string; children: string }) {
  return (
    <span className="flex items-center gap-2.5">
      <span className={`icon-tile tone-${tone} h-8 w-8`}><Icon size={16} /></span>
      {children}
    </span>
  )
}

function ToggleRow({ title, hint, checked, onChange, compact }: {
  title: string
  hint: ReactNode
  checked: boolean
  onChange: (checked: boolean) => void
  compact?: boolean
}) {
  return (
    <label className={compact ? `${s.toggleRow} ${s.compact}` : s.toggleRow}>
      <span>
        <strong>{title}</strong>
        <small>{hint}</small>
      </span>
      <input checked={checked} onChange={(e) => onChange(e.target.checked)} type="checkbox" role="switch" className={s.switch} />
    </label>
  )
}

export default function SettingView() {
  const [form, setForm] = useState<SettingForm>(defaultForm)
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [success, setSuccess] = useState('')

  const set = <K extends keyof SettingForm>(key: K, value: SettingForm[K]) => setForm((f) => ({ ...f, [key]: value }))

  const load = useCallback(async (clearFeedback = true) => {
    setLoading(true)
    if (clearFeedback) {
      setError('')
      setSuccess('')
    }
    try {
      const { data } = await client.get('/settings')
      setForm(formFromSettings(data.data || {}))
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    load()
  }, [load])

  async function saveAllSettings() {
    setError('')
    setSuccess('')
    const validationError = validateForm(form)
    if (validationError) {
      setError(validationError)
      return
    }
    setSaving(true)
    try {
      const payload = settingsPayload(form)
      await Promise.all(
        Object.entries(payload).map(([key, value]) =>
          client.put(`/settings/${key}`, { value }, idem(`setting-${key}`)),
        ),
      )
      setSuccess('设置已保存')
      // Keep the success message while refreshing from the server.
      await load(false)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className="space-y-5">
      <div className="toolbar">
        <span className="text-[13px] muted">按门店保存运营参数，无需编辑 JSON。</span>
        <button className="btn btn-soft" disabled={loading} onClick={() => load()}>
          <RefreshCw size={15} />
          刷新
        </button>
      </div>

      {error && <Notice kind="error">{error}</Notice>}
      {success && <Notice kind="success">{success}</Notice>}

      <div className={s.settingsGrid}>
        <section className={`kpi-card ${s.settingSection}`}>
          <CardHeader title={<SectionTitle icon={ToggleRight} tone="coral">功能开关</SectionTitle>} sub="Features" />
          <ToggleRow title="短信通知" hint="控制 sms 渠道是否实际发送。" checked={form.smsEnabled} onChange={(v) => set('smsEnabled', v)} />
          <ToggleRow title="微信公众号通知" hint="开启后 mock WeChat MP 通知记为 sent。" checked={form.wechatEnabled} onChange={(v) => set('wechatEnabled', v)} />
          <ToggleRow title="线上预约" hint="允许顾客端提交自助预约。" checked={form.onlineBookingEnabled} onChange={(v) => set('onlineBookingEnabled', v)} />
        </section>

        <section className={`kpi-card ${s.settingSection}`}>
          <CardHeader title={<SectionTitle icon={Clock} tone="sky">营业与预约</SectionTitle>} sub="Hours · Appointments" />
          <div className={`${s.fieldGrid} ${s.two}`}>
            <label className="label">开门时间<input value={form.businessOpen} onChange={(e) => set('businessOpen', e.target.value)} type="time" className="field" /></label>
            <label className="label">打烊时间<input value={form.businessClose} onChange={(e) => set('businessClose', e.target.value)} type="time" className="field" /></label>
          </div>
          <div className={`${s.fieldGrid} ${s.three}`}>
            <label className="label">取消截止小时<input value={numberField(form.cancelDeadlineHours)} onChange={(e) => set('cancelDeadlineHours', toNumber(e.target.value))} type="number" min="0" max="720" step="1" className="field" /></label>
            <label className="label">到店提醒提前小时<input value={numberField(form.visitReminderHours)} onChange={(e) => set('visitReminderHours', toNumber(e.target.value))} type="number" min="0" max="720" step="1" className="field" /></label>
            <label className="label">疫苗提醒天数<input value={numberField(form.vaccineRemindDays)} onChange={(e) => set('vaccineRemindDays', toNumber(e.target.value))} type="number" min="1" max="3650" step="1" className="field" /></label>
          </div>
        </section>

        <section className={`kpi-card ${s.settingSection}`}>
          <CardHeader title={<SectionTitle icon={House} tone="honey">寄养退房规则</SectionTitle>} sub="Boarding check-out" />
          <div className={`${s.fieldGrid} ${s.two}`}>
            <label className="label">计费取整
              <select value={form.checkoutRound} onChange={(e) => set('checkoutRound', e.target.value as SettingForm['checkoutRound'])} className="field">
                <option value="ceil">向上取整</option>
                <option value="floor">向下取整</option>
                <option value="round">四舍五入</option>
              </select>
            </label>
            <label className="label">最少计费晚数<input value={numberField(form.minNights)} onChange={(e) => set('minNights', toNumber(e.target.value))} type="number" min="1" max="365" step="1" className="field" /></label>
          </div>
          <ToggleRow compact title="寄养参与会员折扣" hint="默认关闭，寄养按原价计费。" checked={form.applyMemberDiscount} onChange={(v) => set('applyMemberDiscount', v)} />
        </section>

        <section className={`kpi-card ${s.settingSection}`}>
          <CardHeader title={<SectionTitle icon={Gift} tone="pine">库存、会员与积分</SectionTitle>} sub="Inventory · Members · Points" />
          <ToggleRow title="允许负库存" hint="关闭时库存不足会阻止出库。" checked={form.allowNegativeInventory} onChange={(v) => set('allowNegativeInventory', v)} />
          <ToggleRow title="允许会员降级" hint="关闭时会员等级只升不降。" checked={form.allowMemberDowngrade} onChange={(v) => set('allowMemberDowngrade', v)} />
          <div className={`${s.fieldGrid} ${s.three}`}>
            <label className="label">沉默会员天数<input value={numberField(form.churnDays)} onChange={(e) => set('churnDays', toNumber(e.target.value))} type="number" min="1" max="3650" step="1" className="field" /></label>
            <label className="label">每元积分<input value={numberField(form.pointsPerYuan)} onChange={(e) => set('pointsPerYuan', toNumber(e.target.value))} type="number" min="0" max="100" step="0.1" className="field" /></label>
            <label className="label">按等级倍率
              <select value={String(form.pointsByTierRate)} onChange={(e) => set('pointsByTierRate', e.target.value === 'true')} className="field">
                <option value="true">开启</option>
                <option value="false">关闭</option>
              </select>
            </label>
          </div>
          <ToggleRow compact title="充值赠送积分" hint="默认关闭，充值不计积分。" checked={form.rechargeEarnPoints} onChange={(v) => set('rechargeEarnPoints', v)} />
        </section>
      </div>

      <div className={s.saveBar}>
        <span className="text-[13px] muted">修改会应用到当前门店</span>
        <button className="btn btn-primary min-w-40" disabled={loading || saving} onClick={saveAllSettings}>
          <Save size={16} />
          {saving ? '保存中...' : '保存全部设置'}
        </button>
      </div>

      <IntegrationSettings />
    </div>
  )
}
