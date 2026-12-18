// Run: node --test miniprogram/test/subscribe.test.js
const test = require('node:test')
const assert = require('node:assert/strict')
const { fakeWx, loadPage, ok, tap } = require('./harness')

const STORE = 'pawprint.pickedStore'
const TEMPLATES = { appointment_confirmed: 'T-CONF', visit_reminder: 'T-VISIT', vaccine_due: 'T-VAC' }

function setup(extra = {}) {
  const recorded = []
  const wx = fakeWx({
    'POST /wx/auth/login': () => ok({ customer_id: 5, token: 'tok' }),
    'GET /wx/subscribe-templates': () => ok(TEMPLATES),
    'POST /wx/subscriptions': (r) => { recorded.push(r.data); return ok({ recorded: r.data.accepted.length }) },
    'GET /wx/pets': () => ok([{ id: 41, name: '可乐', species: 1 }]),
    'GET /wx/available-slots': (r) => ok([{ start: `${r.query.date}T02:00:00Z`, label: '10:00', available: true }]),
    'POST /wx/appointments': () => ok({ id: 900 }, 201),
    'GET /wx/me': () => ok({ name: 'x', phone: '', tier: null, next_tier: null, wallet_balance: 0, points_balance: 0, total_spend: 0 }),
    ...extra,
  })
  wx.storage[STORE] = { id: 3, name: '静安店' }
  return { wx, recorded }
}

test('booking asks to allow the confirmation and the reminder, and records what was allowed', async () => {
  const { wx, recorded } = setup()
  wx.subscribeAnswer = { 'T-VISIT': 'accept' }
  const page = loadPage('book', wx)
  await page.onLoad({ offeringId: '8', name: 'x', price: '100', duration: '60' })
  page.pickSlot(tap({ start: page.data.slots[0].start, available: true }))
  await page.submit()
  assert.deepEqual(wx.log.subscribePrompts, [['T-CONF', 'T-VISIT']])
  assert.deepEqual(recorded, [{ store_id: 3, accepted: ['T-VISIT'] }])
  // The prompt came before the booking request.
  const urls = wx.log.requests.map((r) => r.url)
  assert.ok(urls.findIndex((u) => u.endsWith('/wx/subscriptions')) < urls.findIndex((u) => u.endsWith('/wx/appointments')))
  assert.deepEqual(wx.log.nav.at(-1), ['switchTab', '/pages/my/my'])
})

test('declining, or a merchant without templates, still books', async () => {
  const { wx, recorded } = setup()
  const page = loadPage('book', wx)
  await page.onLoad({ offeringId: '8', name: 'x', price: '100', duration: '60' })
  page.pickSlot(tap({ start: page.data.slots[0].start, available: true }))
  await page.submit()
  assert.equal(recorded.length, 0)
  assert.deepEqual(wx.log.nav.at(-1), ['switchTab', '/pages/my/my'])

  const none = setup({ 'GET /wx/subscribe-templates': () => ok({}) })
  const p2 = loadPage('book', none.wx)
  await p2.onLoad({ offeringId: '8', name: 'x', price: '100', duration: '60' })
  p2.pickSlot(tap({ start: p2.data.slots[0].start, available: true }))
  await p2.submit()
  assert.equal(none.wx.log.subscribePrompts, undefined)
  assert.deepEqual(none.wx.log.nav.at(-1), ['switchTab', '/pages/my/my'])
})

test('member page offers vaccine reminders when the merchant set them up', async () => {
  const { wx, recorded } = setup()
  wx.subscribeAnswer = { 'T-VAC': 'accept' }
  const page = loadPage('member', wx)
  await page.onShow()
  assert.equal(page.data.canRemindVaccine, true)
  await page.remindVaccine()
  assert.deepEqual(wx.log.subscribePrompts, [['T-VAC']])
  assert.deepEqual(recorded, [{ store_id: 3, accepted: ['T-VAC'] }])
  assert.equal(wx.log.toasts.at(-1), '已开启，疫苗到期前会通过微信提醒你')

  const none = setup({ 'GET /wx/subscribe-templates': () => ok({ visit_reminder: 'T-VISIT' }) })
  const p2 = loadPage('member', none.wx)
  await p2.onShow()
  assert.equal(p2.data.canRemindVaccine, false)
})
