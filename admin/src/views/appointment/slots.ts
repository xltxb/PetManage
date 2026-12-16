// Store time helpers for booking. The backend computes slots in the store's
// time zone (Asia/Shanghai), so the form works in that zone too, whatever the
// browser's own time zone is.

export const STORE_TZ = 'Asia/Shanghai'
const STORE_UTC_OFFSET = '+08:00'
const SLOT_MIN = 30

/** The store's current date (YYYY-MM-DD) and time (HH:MM). */
export function storeNow(now = new Date()) {
  const parts = new Intl.DateTimeFormat('en-CA', {
    timeZone: STORE_TZ, year: 'numeric', month: '2-digit', day: '2-digit',
    hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
  }).formatToParts(now)
  const get = (type: string) => parts.find((p) => p.type === type)?.value || ''
  return { date: `${get('year')}-${get('month')}-${get('day')}`, time: `${get('hour')}:${get('minute')}` }
}

function toMinutes(hhmm: string) {
  const [h, m] = hhmm.split(':').map(Number)
  return h * 60 + m
}

function toHHMM(minutes: number) {
  return `${String(Math.floor(minutes / 60)).padStart(2, '0')}:${String(minutes % 60).padStart(2, '0')}`
}

/**
 * Start times (HH:MM) at which a service of durationMin fits: every 30-minute
 * slot it covers must be free. slots are the backend's free "HH:MM-HH:MM"
 * slots for the day. On the store's current day, past start times are dropped.
 */
export function bookableStarts(slots: string[], durationMin: number, date: string, now = storeNow()) {
  const free = new Set(slots.map((s) => toMinutes(s.slice(0, 5))))
  const needed = Math.max(1, Math.ceil(durationMin / SLOT_MIN))
  const earliest = date === now.date ? toMinutes(now.time) : -1
  const starts: string[] = []
  for (const start of [...free].sort((a, b) => a - b)) {
    if (start < earliest) continue
    let fits = true
    for (let k = 1; k < needed; k++) {
      if (!free.has(start + k * SLOT_MIN)) {
        fits = false
        break
      }
    }
    if (fits) starts.push(toHHMM(start))
  }
  return starts
}

/** Month/day and time of a timestamp in the store's time zone, e.g. "12/16 09:30". */
export function formatStoreTime(iso: string) {
  return new Date(iso).toLocaleString('zh-CN', {
    timeZone: STORE_TZ, month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
  })
}

/** An RFC 3339 timestamp for a store-local date and HH:MM time. */
export function storeTimestamp(date: string, hhmm: string) {
  return `${date}T${hhmm}:00${STORE_UTC_OFFSET}`
}
