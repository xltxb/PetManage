// Run: node --test miniprogram/test/messages.test.js
const test = require('node:test')
const assert = require('node:assert/strict')
const { fakeWx, loadPage, ok, tap, tick } = require('./harness')

const STORE = 'pawprint.pickedStore'

function msg(id, read, extra = {}) {
  return {
    id, code: 'appointment_confirmed', title: '预约成功', content: `内容 ${id}`, store_name: '静安店',
    created_at: '2031-03-04T17:30:00Z', read, link: '/pages/my/my', ...extra,
  }
}

function setup(messages) {
  const calls = { read: 0 }
  const wx = fakeWx({
    'POST /wx/auth/login': () => ok({ customer_id: 5, token: 'tok' }),
    'GET /wx/messages': () => ok(messages),
    'GET /wx/messages/unread-count': () => ok({ count: messages.filter((m) => !m.read).length }),
    'POST /wx/messages/read': () => {
      calls.read++
      messages.forEach((m) => { m.read = true })
      return ok(null)
    },
  })
  wx.storage[STORE] = { id: 3, name: '静安店' }
  return { wx, calls }
}

test('messages: lists, then marks read and clears the tab badge', async () => {
  const { wx, calls } = setup([msg(2, false), msg(1, true, { code: 'vaccine_due', link: '' })])
  const page = loadPage('messages', wx)
  page.onLoad({})
  await page.onShow()
  assert.deepEqual(page.data.list[0], {
    id: 2, title: '预约成功', content: '内容 2', store: '静安店', when: '2031-03-05 01:30', read: false, link: '/pages/my/my',
  })
  // The dot stays for this visit; the server now has it read.
  assert.equal(page.data.list[0].read, false)
  assert.equal(calls.read, 1)
  assert.deepEqual(wx.log.badge, { index: 2, text: '' })

  // A second visit with nothing unread does not post again.
  await page.onShow()
  assert.equal(calls.read, 1)
  assert.equal(page.data.list[0].read, true)
})

test('messages: a message with a link opens it; tab pages by switchTab', async () => {
  const { wx } = setup([msg(2, true)])
  const page = loadPage('messages', wx)
  page.onLoad({ id: '2' })
  await page.onShow()
  assert.equal(page.data.focus, 2)
  page.open(tap({ link: '/pages/my/my' }))
  assert.deepEqual(wx.log.nav.at(-1), ['switchTab', '/pages/my/my'])
  page.open(tap({ link: '/pages/orders/orders' }))
  assert.deepEqual(wx.log.nav.at(-1), ['navigateTo', '/pages/orders/orders'])
  const before = wx.log.nav.length
  page.open(tap({ link: '' }))
  assert.equal(wx.log.nav.length, before)
})

test('messages: without a store asks to pick one', async () => {
  const wx = fakeWx({})
  const page = loadPage('messages', wx)
  page.onLoad({})
  await page.onShow()
  assert.equal(page.data.noStore, true)
  assert.equal(wx.log.requests.length, 0)
})

test('tab pages show the unread count once logged in', async () => {
  const { wx } = setup([msg(3, false), msg(2, false), msg(1, true)])
  // Not logged in: no badge request (not worth a login).
  const stores = loadPage('stores', wx)
  stores.onShow()
  await tick()
  assert.equal(wx.log.badge, undefined)
  assert.ok(!wx.log.requests.some((r) => r.url.includes('unread-count')))

  wx.storage['pawprint.customerToken'] = 'tok'
  const again = loadPage('stores', wx)
  again.onShow()
  for (let i = 0; i < 5; i++) await tick()
  assert.deepEqual(wx.log.badge, { index: 2, text: '2' })
})
