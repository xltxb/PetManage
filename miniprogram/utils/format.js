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

module.exports = { money, dayTabs, dateTime, statusLabel, canCancel, SPECIES, speciesLabel, petError }
