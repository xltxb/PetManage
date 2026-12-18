// Display helpers for the pages. Stores keep Beijing time, whatever the
// phone's time zone, so dates are computed in UTC+8.

const STORE_OFFSET_MS = 8 * 3600 * 1000
const WEEKDAYS = ['周日', '周一', '周二', '周三', '周四', '周五', '周六']

// money formats cents as ¥ with two decimals.
function money(cents) {
  return `¥${(Number(cents || 0) / 100).toFixed(2)}`
}

// storeParts is the store-local calendar date and clock of an instant.
function storeParts(date) {
  const d = new Date(new Date(date).getTime() + STORE_OFFSET_MS)
  return {
    y: d.getUTCFullYear(), m: d.getUTCMonth() + 1, d: d.getUTCDate(),
    wd: d.getUTCDay(), hh: d.getUTCHours(), mm: d.getUTCMinutes(),
  }
}

const pad = (n) => String(n).padStart(2, '0')

// dayTabs lists the next `count` store-local days from `now`:
// [{ date: 'YYYY-MM-DD', title: '今天' | '明天' | '周三', sub: '3/5' }].
function dayTabs(now, count) {
  const out = []
  for (let i = 0; i < count; i++) {
    const p = storeParts(new Date(now).getTime() + i * 86400000)
    out.push({
      date: `${p.y}-${pad(p.m)}-${pad(p.d)}`,
      title: i === 0 ? '今天' : i === 1 ? '明天' : WEEKDAYS[p.wd],
      sub: `${p.m}/${p.d}`,
    })
  }
  return out
}

// dateTime formats an instant as "3月5日 周三 10:00" in store time.
function dateTime(date) {
  const p = storeParts(date)
  return `${p.m}月${p.d}日 ${WEEKDAYS[p.wd]} ${pad(p.hh)}:${pad(p.mm)}`
}

const STATUS = {
  pending: '待到店', arrived: '已到店', in_progress: '服务中',
  completed: '已完成', cancelled: '已取消', no_show: '未到店',
}

function statusLabel(status) {
  return STATUS[status] || status
}

// Only a booking not yet started can be cancelled by the customer (the
// server also enforces the store's cancel deadline).
function canCancel(appt) {
  return appt.status === 'pending'
}

const SPECIES = [{ value: 1, label: '狗狗' }, { value: 2, label: '猫咪' }, { value: 9, label: '其他' }]

function speciesLabel(value) {
  const s = SPECIES.find((x) => x.value === value)
  return s ? s.label : '其他'
}

// petError checks the add-pet form; '' when it is fine.
function petError({ name, species }) {
  const n = (name || '').trim()
  if (!n) return '请填写宠物名字'
  if (n.length > 32) return '宠物名字最多 32 字'
  if (!SPECIES.some((s) => s.value === species)) return '请选择宠物种类'
  return ''
}

// signedMoney shows a stored-value change: +¥500.00 / -¥120.00.
function signedMoney(cents) {
  const n = Number(cents || 0)
  return `${n < 0 ? '-' : '+'}${money(Math.abs(n))}`
}

function signedPoints(n) {
  return `${n < 0 ? '' : '+'}${n}`
}

const LEDGER_TYPES = {
  wallet: { recharge: '充值', consume: '消费', refund: '退款', adjust: '余额调整', merge: '合并小程序账户' },
  points: { earn: '消费得积分', redeem: '积分抵扣', adjust: '积分调整', expire: '积分过期', merge: '合并小程序账户' },
}

function ledgerLabel(kind, type) {
  return (LEDGER_TYPES[kind] || {})[type] || type
}

// dateMinute formats an instant as "2031-03-05 10:00" in store time.
function dateMinute(date) {
  if (!date) return ''
  const p = storeParts(date)
  return `${p.y}-${pad(p.m)}-${pad(p.d)} ${pad(p.hh)}:${pad(p.mm)}`
}

const ORDER_STATUS = { paid: '已支付', refunded: '已退款' }
const BIZ_TYPES = { service: '服务', boarding: '寄养', retail: '商品', recharge: '充值', mixed: '综合' }
const METHODS = { wechat: '微信', alipay: '支付宝', pos: '刷卡', cash: '现金', wallet: '储值' }

function orderStatusLabel(s) {
  return ORDER_STATUS[s] || s
}

function bizTypeLabel(t) {
  return BIZ_TYPES[t] || t
}

function methodsLabel(methods) {
  return (methods || '').split(',').filter(Boolean).map((m) => METHODS[m] || m).join(' + ')
}

// discountLabel turns a discount rate (95 = 5% off) into "95 折" or "无折扣".
function discountLabel(rate) {
  if (!rate || rate >= 100) return '无折扣'
  return `${rate % 10 === 0 ? rate / 10 : (rate / 10).toFixed(1)} 折`
}

// tierProgress is how far total spend is toward the next tier:
// { percent: 0-100, gapText: '再消费 ¥1200.00 升级金卡' }, or null at the top.
function tierProgress(me) {
  if (!me || !me.next_tier) return null
  const from = (me.tier && me.tier.min_total_spend) || 0
  const to = me.next_tier.min_total_spend
  const span = Math.max(to - from, 1)
  const percent = Math.max(0, Math.min(100, Math.floor(((me.total_spend - from) / span) * 100)))
  const gap = Math.max(to - me.total_spend, 0)
  return { percent, gapText: `再消费 ${money(gap)} 升级${me.next_tier.name}` }
}

module.exports = {
  money, dayTabs, dateTime, statusLabel, canCancel, SPECIES, speciesLabel, petError,
  signedMoney, signedPoints, ledgerLabel, dateMinute, orderStatusLabel, bizTypeLabel, methodsLabel,
  discountLabel, tierProgress,
}
