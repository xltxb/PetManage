// Dates and times in the store's time zone.
//
// The store runs on Beijing time (Asia/Shanghai) and so does the backend's
// slot logic, so the admin shows and enters times in that zone whatever the
// browser's own time zone is.
//
// Two kinds of value come from the API:
// - timestamps (scheduled_start, actual_check_in, created_at, ...): an
//   instant, shown in the store's time zone;
// - dates (birthday, performed_at, recorded_at, ...): a calendar day stored
//   in a DATE column and returned as UTC midnight; shown as that day, with
//   no time zone conversion, and sent back as UTC midnight.

export const STORE_TZ = 'Asia/Shanghai'
const STORE_UTC_OFFSET = '+08:00'

/** The store's current date (YYYY-MM-DD) and time (HH:MM). */
export function storeNow(now = new Date()) {
  const parts = new Intl.DateTimeFormat('en-CA', {
    timeZone: STORE_TZ, year: 'numeric', month: '2-digit', day: '2-digit',
    hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
  }).formatToParts(now)
  const get = (type: string) => parts.find((p) => p.type === type)?.value || ''
  return { date: `${get('year')}-${get('month')}-${get('day')}`, time: `${get('hour')}:${get('minute')}` }
}

/** The store's date (YYYY-MM-DD) today, or a number of days or years away from it. */
export function storeDate({ days = 0, years = 0 } = {}, now = new Date()) {
  const [y, m, d] = storeNow(now).date.split('-').map(Number)
  // Calendar arithmetic on a UTC date, so no time zone can shift the day.
  const date = new Date(Date.UTC(y + years, m - 1, d + days))
  return date.toISOString().slice(0, 10)
}

/** An RFC 3339 timestamp for a store-local date and HH:MM time. */
export function storeTimestamp(date: string, hhmm: string) {
  return `${date}T${hhmm}:00${STORE_UTC_OFFSET}`
}

/** Month/day and time of a timestamp in the store's time zone, e.g. "12/16 09:30". */
export function formatStoreTime(iso: string) {
  return new Date(iso).toLocaleString('zh-CN', {
    timeZone: STORE_TZ, month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
  })
}

/** The store-local date of a timestamp, e.g. "2026/12/16"; '-' when empty. */
export function formatStoreDate(iso?: string | null) {
  return iso ? new Date(iso).toLocaleDateString('zh-CN', { timeZone: STORE_TZ }) : '-'
}

/** The store-local date and time of a timestamp, e.g. "2026/12/16 09:30:00"; '-' when empty. */
export function formatStoreDateTime(iso?: string | null) {
  return iso ? new Date(iso).toLocaleString('zh-CN', { timeZone: STORE_TZ, hour12: false }) : '-'
}

/** A date-only value from the API, e.g. "2026/3/12"; '-' when empty. */
export function formatDateOnly(iso?: string | null) {
  return iso ? new Date(iso).toLocaleDateString('zh-CN', { timeZone: 'UTC' }) : '-'
}

/** A YYYY-MM-DD date as the API expects a date-only value (UTC midnight). */
export function dateOnlyValue(date: string) {
  return `${date}T00:00:00Z`
}
