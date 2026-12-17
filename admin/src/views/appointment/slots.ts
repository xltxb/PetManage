// Start times for booking. The backend computes free slots in the store's
// time zone, so the store's clock decides which start times have passed.

import { storeNow } from '../../lib/storeTime.ts'

const SLOT_MIN = 30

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
