// Run: node --test miniprogram/test/pages.test.js
const test = require('node:test')
const assert = require('node:assert/strict')
const { fakeWx, loadPage, ok, fail, tap, tick } = require('./harness')

const STORE = 'pawprint.pickedStore'
const login = () => ok({ customer_id: 5, token: 'tok' })

test('stores: lists stores, remembers the pick and opens services', async () => {
  const wx = fakeWx({
    'GET /wx/stores': () => ok([{ id: 3, name: '静安店', address: '南京西路 1 号', phone: '' }, { id: 4, name: '徐汇店' }]),
  })
  const page = loadPage('stores', wx)
  await page.onLoad()
  assert.equal(page.data.stores.length, 2)
  assert.equal(wx.log.requests[0].header['X-Wx-AppId'], 'wxTEST')
  page.choose(tap({ id: 3 }))
  assert.deepEqual(wx.storage[STORE], { id: 3, name: '静安店', address: '南京西路 1 号' })
  assert.deepEqual(wx.log.nav.at(-1), ['navigateTo', '/pages/services/services'])

  // Next launch marks the store picked last time.
  const again = loadPage('stores', wx)
  await again.onLoad()
  assert.equal(again.data.pickedId, 3)
})

test('stores: shows the server message on failure', async () => {
  const wx = fakeWx({ 'GET /wx/stores': () => fail(404, 40400, '小程序未登记') })
  const page = loadPage('stores', wx)
  await page.onLoad()
  assert.equal(page.data.error, '小程序未登记')
})

test('services: without a picked store goes back to the store list', async () => {
  const wx = fakeWx({})
  const page = loadPage('services', wx)
  await page.onLoad()
  assert.deepEqual(wx.log.nav, [['redirectTo', '/pages/stores/stores']])
})

test('services: lists offerings with prices and opens booking', async () => {
  const wx = fakeWx({
    'GET /wx/service-offerings': (r) => {
      assert.equal(r.query.store_id, '3')
      return ok([{ id: 8, name: '全套 SPA', price: 26800, duration_min: 90 }])
    },
  })
  wx.storage[STORE] = { id: 3, name: '静安店' }
  const page = loadPage('services', wx)
  await page.onLoad()
  assert.equal(page.data.offerings[0].priceText, '¥268.00')
  page.choose(tap({ id: 8 }))
  assert.deepEqual(wx.log.nav.at(-1), ['navigateTo', '/pages/book/book?offeringId=8&name=%E5%85%A8%E5%A5%97%20SPA&price=26800&duration=90'])
})

function bookingWx(extra = {}) {
  const state = { pets: [], slotsAsked: [], booked: null }
  const wx = fakeWx({
    'POST /wx/auth/login': login,
    'GET /wx/pets': () => ok(state.pets),
    'POST /wx/pets': (r) => {
      const pet = { id: 70 + state.pets.length, name: r.data.name, species: r.data.species, breed: r.data.breed }
      state.pets.push(pet)
      return ok(pet, 201)
    },
    'GET /wx/available-slots': (r) => {
      state.slotsAsked.push(r.query.date)
      return ok([
        { start: `${r.query.date}T02:00:00Z`, label: '10:00', available: true },
        { start: `${r.query.date}T02:30:00Z`, label: '10:30', available: false },
      ])
    },
    'POST /wx/appointments': (r) => {
      state.booked = r.data
      return ok({ id: 900 }, 201)
    },
    ...extra,
  })
  wx.storage[STORE] = { id: 3, name: '静安店' }
  return { wx, state }
}

const BOOK_QUERY = { offeringId: '8', name: '%E6%B4%97%E6%BE%A1', price: '8800', duration: '60' }

test('book: first-time customer adds a pet, picks a slot and books', async () => {
  const { wx, state } = bookingWx()
  const page = loadPage('book', wx)
  await page.onLoad(BOOK_QUERY)
  assert.equal(page.data.offering.name, '洗澡')
  assert.equal(page.data.offering.priceText, '¥88.00')
  assert.equal(page.data.days.length, 7)
  assert.equal(page.data.days[0].title, '今天')
  assert.deepEqual(state.slotsAsked, [page.data.days[0].date])
  // No pets yet: the add form is open.
  assert.equal(page.data.adding, true)

  // An empty name is refused before any request.
  await page.addPet()
  assert.equal(page.data.newPetError, '请填写宠物名字')

  page.onPetName({ detail: { value: ' 豆豆 ' } })
  page.pickSpecies(tap({ value: 2 }))
  await page.addPet()
  assert.equal(page.data.newPetError, '')
  assert.equal(page.data.adding, false)
  assert.equal(page.data.petId, 70)
  assert.equal(page.data.pets[0].speciesText, '猫咪')
  const petReq = wx.log.requests.find((r) => r.method === 'POST' && r.url.endsWith('/wx/pets'))
  assert.deepEqual(petReq.data, { store_id: 3, name: '豆豆', species: 2, breed: '', gender: 0 })
  assert.ok(petReq.header['Idempotency-Key'])

  // A full slot cannot be picked; a free one can.
  page.pickSlot(tap({ start: page.data.slots[1].start, available: false }))
  assert.equal(page.data.start, '')
  const day2 = page.data.days[1].date
  await page.pickDay(tap({ date: day2 }))
  page.pickSlot(tap({ start: `${day2}T02:00:00Z`, available: true }))

  await page.submit()
  assert.deepEqual(state.booked, {
    store_id: 3, pet_id: 70, service_offering_id: 8, scheduled_start: `${day2}T02:00:00Z`,
  })
  assert.deepEqual(wx.log.nav.at(-1), ['switchTab', '/pages/my/my'])
  assert.equal(page.data.submitting, false)
})

test('book: a single pet is picked for the customer; a full slot reloads the times', async () => {
  const { wx, state } = bookingWx({
    'POST /wx/appointments': () => fail(422, 42200, '该时段已约满，请选择其他时间'),
  })
  state.pets.push({ id: 41, name: '可乐', species: 1, breed: '柯基' })
  const page = loadPage('book', wx)
  await page.onLoad(BOOK_QUERY)
  assert.equal(page.data.petId, 41)
  assert.equal(page.data.adding, false)

  // Submitting without a time asks for one.
  await page.submit()
  assert.equal(wx.log.toasts.at(-1), '请选择预约时间')

  page.pickSlot(tap({ start: page.data.slots[0].start, available: true }))
  const asked = state.slotsAsked.length
  await page.submit()
  assert.equal(wx.log.toasts.at(-1), '该时段已约满，请选择其他时间')
  assert.equal(state.slotsAsked.length, asked + 1)
  assert.equal(wx.log.nav.length, 0)
})

test('book: an answer for a day already left is ignored', async () => {
  const { wx } = bookingWx()
  const page = loadPage('book', wx)
  await page.onLoad(BOOK_QUERY)
  const d1 = page.data.days[1].date
  const d2 = page.data.days[2].date
  const first = page.pickDay(tap({ date: d1 }))
  const second = page.pickDay(tap({ date: d2 }))
  await Promise.all([first, second])
  assert.equal(page.data.date, d2)
  assert.ok(page.data.slots.every((s) => s.start.startsWith(d2)))
})

test('my: lists appointments in store time and cancels after confirming', async () => {
  let rows = [
    { id: 900, store_id: 3, store_name: '静安店', status: 'pending', scheduled_start: '2031-03-05T02:00:00Z', pet_name: '豆豆', service_name: '洗澡' },
    { id: 901, store_id: 3, store_name: '静安店', status: 'arrived', scheduled_start: '2031-03-05T06:00:00Z', pet_name: '可乐', service_name: '美容' },
  ]
  const cancelled = []
  const wx = fakeWx({
    'POST /wx/auth/login': login,
    'GET /wx/appointments': () => ok(rows),
    'POST /wx/appointments/900/cancel': (r) => {
      assert.equal(r.query.store_id, '3')
      cancelled.push(900)
      rows = rows.map((a) => (a.id === 900 ? { ...a, status: 'cancelled' } : a))
      return ok(null)
    },
  })
  wx.storage[STORE] = { id: 3, name: '静安店' }
  const page = loadPage('my', wx)
  await page.onShow()
  assert.equal(page.data.list[0].when, '3月5日 周三 10:00')
  assert.equal(page.data.list[0].statusText, '待到店')
  assert.equal(page.data.list[0].cancellable, true)
  assert.equal(page.data.list[1].cancellable, false)

  // Saying no keeps the booking.
  wx.modalAnswer = false
  await page.cancel(tap({ id: 900 }))
  assert.deepEqual(cancelled, [])

  wx.modalAnswer = true
  await page.cancel(tap({ id: 900 }))
  assert.deepEqual(cancelled, [900])
  assert.equal(wx.log.toasts.at(-1), '已取消')
  assert.equal(page.data.list[0].statusText, '已取消')
})

test('my: without a picked store offers to book', async () => {
  const wx = fakeWx({})
  const page = loadPage('my', wx)
  await page.onShow()
  assert.equal(page.data.noStore, true)
  page.goBook()
  assert.deepEqual(wx.log.nav, [['switchTab', '/pages/stores/stores']])
})
