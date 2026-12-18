// Run: node --test miniprogram/utils/api.test.js
const test = require('node:test')
const assert = require('node:assert/strict')
const { createApi, ApiError } = require('./api')

// fakeWx records requests and answers them from a handler.
function fakeWx(handler, { appId = 'wxA', codes = ['code-1', 'code-2'] } = {}) {
  const storage = {}
  const requests = []
  return {
    requests,
    storage,
    getAccountInfoSync: () => ({ miniProgram: { appId } }),
    login: ({ success }) => success({ code: codes.shift() }),
    getStorageSync: (k) => storage[k],
    setStorageSync: (k, v) => { storage[k] = v },
    removeStorageSync: (k) => { delete storage[k] },
    request(opts) {
      requests.push(opts)
      const [status, body] = handler(opts)
      if (status === 0) opts.fail({ errMsg: 'request:fail timeout' })
      else opts.success({ statusCode: status, data: body })
    },
  }
}

const ok = (data, status = 200) => [status, { code: 0, message: 'ok', data }]

test('every request carries the AppID header', async () => {
  const wx = fakeWx(() => ok([{ id: 8, name: '全套SPA' }]))
  const api = createApi({ wx, baseURL: 'https://api.test/api/v1/' })
  const list = await api.listServiceOfferings(3)
  assert.deepEqual(list, [{ id: 8, name: '全套SPA' }])
  const req = wx.requests[0]
  assert.equal(req.url, 'https://api.test/api/v1/wx/service-offerings?store_id=3')
  assert.equal(req.header['X-Wx-AppId'], 'wxA')
  assert.equal(req.header.Authorization, undefined)
})

test('login sends the wx.login code and the store, and keeps the token', async () => {
  const wx = fakeWx(() => ok({ customer_id: 7, token: 'tok-1' }))
  const api = createApi({ wx, baseURL: 'https://api.test/api/v1' })
  await api.login(3)
  const req = wx.requests[0]
  assert.equal(req.method, 'POST')
  assert.equal(req.url, 'https://api.test/api/v1/wx/auth/login')
  assert.deepEqual(req.data, { code: 'code-1', store_id: 3 })
  assert.equal(req.header['X-Wx-AppId'], 'wxA')
  assert.equal(api.isLoggedIn(), true)
  assert.equal(api.customerId(), 7)
})

test('booking logs in first, then sends token, AppID and an idempotency key', async () => {
  const wx = fakeWx((o) => (o.url.endsWith('/wx/auth/login') ? ok({ customer_id: 7, token: 'tok-1' }) : ok({ id: 99 }, 201)))
  const api = createApi({ wx, baseURL: 'https://api.test/api/v1' })
  const appt = await api.createAppointment({
    storeId: 3, petId: 2, serviceOfferingId: 8, scheduledStart: new Date('2030-03-01T02:00:00Z'),
  })
  assert.equal(appt.id, 99)
  const book = wx.requests[1]
  assert.equal(book.header.Authorization, 'Bearer tok-1')
  assert.equal(book.header['X-Wx-AppId'], 'wxA')
  assert.ok(book.header['Idempotency-Key'])
  assert.deepEqual(book.data, { store_id: 3, pet_id: 2, service_offering_id: 8, scheduled_start: '2030-03-01T02:00:00.000Z' })
})

test('an expired token logs in again once and retries', async () => {
  let calls = 0
  const wx = fakeWx((o) => {
    if (o.url.endsWith('/wx/auth/login')) return ok({ customer_id: 7, token: 'tok-new' })
    calls++
    return calls === 1 ? [401, { code: 1001, message: '无效的小程序登录态' }] : ok(null)
  })
  wx.storage['pawprint.customerToken'] = 'tok-old'
  const api = createApi({ wx, baseURL: 'https://api.test/api/v1' })
  await api.cancelAppointment(99, 3)
  const urls = wx.requests.map((r) => r.url)
  assert.deepEqual(urls, [
    'https://api.test/api/v1/wx/appointments/99/cancel?store_id=3',
    'https://api.test/api/v1/wx/auth/login',
    'https://api.test/api/v1/wx/appointments/99/cancel?store_id=3',
  ])
  assert.equal(wx.requests[0].header.Authorization, 'Bearer tok-old')
  assert.equal(wx.requests[2].header.Authorization, 'Bearer tok-new')
})

test('server errors become ApiError with the server message; no retry loop', async () => {
  const wx = fakeWx((o) => (o.url.endsWith('/wx/auth/login')
    ? [404, { code: 2002, message: '小程序未登记' }]
    : [401, { code: 1001, message: '无效的小程序登录态' }]))
  wx.storage['pawprint.customerToken'] = 'tok-old'
  const api = createApi({ wx, baseURL: 'https://api.test/api/v1' })
  await assert.rejects(api.cancelAppointment(1, 3), (err) => {
    assert.ok(err instanceof ApiError)
    assert.equal(err.message, '小程序未登记')
    assert.equal(err.code, 2002)
    assert.equal(err.status, 404)
    return true
  })
  assert.equal(wx.requests.length, 2) // the 401, then the failed re-login
})

test('network failure is an ApiError', async () => {
  const api = createApi({ wx: fakeWx(() => [0]), baseURL: 'https://api.test/api/v1' })
  await assert.rejects(api.listServiceOfferings(3), (err) => err instanceof ApiError && err.status === 0)
})

test('bindPhone keeps the token of the member merged into', async () => {
  const wx = fakeWx((opts) => {
    if (opts.url.endsWith('/wx/auth/login')) return ok({ customer_id: 7, token: 'tok-7' })
    if (opts.url.endsWith('/wx/me/phone')) {
      assert.deepEqual(opts.data, { store_id: 3, code: 'phone-code' })
      assert.equal(opts.header.Authorization, 'Bearer tok-7')
      assert.ok(opts.header['Idempotency-Key'])
      return ok({ customer_id: 2, token: 'tok-2', merged: true, phone: '138****0002' })
    }
    return ok(null)
  })
  const api = createApi({ wx, baseURL: 'https://api.test/api/v1' })
  const got = await api.bindPhone(3, 'phone-code')
  assert.equal(got.merged, true)
  assert.equal(api.customerId(), 2)
  await api.me(3)
  assert.equal(wx.requests.at(-1).header.Authorization, 'Bearer tok-2')
})
