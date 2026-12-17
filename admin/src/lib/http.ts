// Helpers shared by the pages.

/** Formats an amount in cents (分) as yuan with two decimals. */
export function yuan(cents: number | null | undefined) {
  return ((cents || 0) / 100).toFixed(2)
}

/** The backend's error message for a failed request, else a generic one. */
export function errorMessage(err: unknown) {
  const maybe = err as { response?: { data?: { message?: string } }; message?: string }
  return maybe.response?.data?.message || maybe.message || '操作失败'
}

/** Request config with a fresh Idempotency-Key for a write request. */
export function idem(action: string) {
  return { headers: { 'Idempotency-Key': `${action}-${Date.now()}-${Math.random().toString(16).slice(2)}` } }
}

/** Value of a number input: a number, or '' while the input is empty. */
export function numberInput(value: string): number | '' {
  return value === '' ? '' : Number(value)
}

/** A yuan amount typed by staff (e.g. "88" or "12.5") in cents; NaN if not a number. */
export function yuanToCents(value: string) {
  const n = Number(value)
  return value.trim() === '' || !Number.isFinite(n) ? NaN : Math.round(n * 100)
}

/** Cents as a yuan string for an amount input, without trailing zeros. */
export function centsToYuanInput(cents: number) {
  return String(cents / 100)
}
