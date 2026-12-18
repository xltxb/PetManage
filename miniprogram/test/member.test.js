// Run: node --test miniprogram/test/member.test.js
const test = require('node:test')
const assert = require('node:assert/strict')
const { fakeWx, loadPage, ok, fail, tap } = require('./harness')

const STORE = 'pawprint.pickedStore'
const login = () => ok({ customer_id: 5, token: 'tok' })

function withStore(routes) {
  const wx = fakeWx({ 'POST /wx/auth/login': login, ...routes })
  wx.storage[STORE] = { id: 3, name: '静安店' }
  return wx
}

const ME = {
  name: '王女士', phone: '138****5678',
  tier: { name: '银卡', discount_rate: 95, min_total_spend: 100000 },
  next_tier: { name: '金卡', discount_rate: 90, min_total_spend: 300000 },
  wallet_balance: 38000, points_balance: 320, total_spend: 180000,
}

test('member: shows the card, balances and progress to the next tier', async () => {
  const wx = withStore({ 'GET /wx/me': () => ok(ME) })
  const page = loadPage('member', wx)
  await page.onShow()
  assert.deepEqual(page.data.card, {
    tierName: '银卡', discount: '9.5 折', wallet: '¥380.00', totalSpend: '¥1800.00',
    progress: { percent: 40, gapText: '再消费 ¥1200.00 升级金卡' },
  })
  // It logged in first, and every request named the mini-program.
  assert.ok(wx.log.requests.every((r) => r.header['X-Wx-AppId'] === 'wxTEST'))
  assert.equal(wx.log.requests.at(-1).header.Authorization, 'Bearer tok')

  page.open(tap({ url: '/pages/orders/orders' }))
  assert.deepEqual(wx.log.nav.at(-1), ['navigateTo', '/pages/orders/orders'])
})

test('member: top tier and no store', async () => {
  const wx = withStore({ 'GET /wx/me': () => ok({ ...ME, tier: { name: '金卡', discount_rate: 100 }, next_tier: null }) })
  const page = loadPage('member', wx)
  await page.onShow()
  assert.equal(page.data.card.progress, null)
  assert.equal(page.data.card.discount, '无折扣')

  const none = fakeWx({})
  const empty = loadPage('member', none)
  await empty.onShow()
  assert.equal(empty.data.noStore, true)
  assert.equal(none.log.requests.length, 0)
})

test('member: shows the server message on failure', async () => {
  const wx = withStore({ 'GET /wx/me': () => fail(500, 50000, '服务器开小差了') })
  const page = loadPage('member', wx)
  await page.onShow()
  assert.equal(page.data.error, '服务器开小差了')
})

function rows(n, from, make) {
  return Array.from({ length: n }, (_, i) => make(from + i))
}

test('ledger: wallet history pages until a short page', async () => {
  const asked = []
  const wx = withStore({
    'GET /wx/wallet-transactions': (r) => {
      asked.push(`${r.query.page}/${r.query.page_size}`)
      const n = r.query.page === '1' ? 20 : 3
      return ok(rows(n, (Number(r.query.page) - 1) * 20, (i) => ({
        id: 100 - i, type: i === 0 ? 'consume' : 'recharge', amount: i === 0 ? -12000 : 50000,
        balance_after: 38000, store_name: '静安店', created_at: '2031-03-04T17:30:00Z',
      })))
    },
  })
  const page = loadPage('ledger', wx)
  await page.onLoad({ kind: 'wallet' })
  assert.equal(page.data.list.length, 20)
  assert.deepEqual(page.data.list[0], {
    id: 100, label: '消费', store: '静安店', when: '2031-03-05 01:30',
    amount: '-¥120.00', plus: false, balance: '¥380.00',
  })
  assert.equal(page.data.list[1].amount, '+¥500.00')
  assert.equal(page.data.hasMore, true)
  await page.onReachBottom()
  assert.equal(page.data.list.length, 23)
  assert.equal(page.data.hasMore, false)
  // Nothing more to load.
  await page.onReachBottom()
  assert.deepEqual(asked, ['1/20', '2/20'])
  // Pull to refresh starts over.
  await page.onPullDownRefresh()
  assert.equal(page.data.list.length, 20)
})

test('ledger: points history', async () => {
  const wx = withStore({
    'GET /wx/points-transactions': () => ok([{ id: 1, type: 'earn', amount: 120, balance_after: 320, store_name: '静安店', created_at: '2031-03-05T02:00:00Z' }]),
  })
  const page = loadPage('ledger', wx)
  await page.onLoad({ kind: 'points' })
  assert.equal(page.data.kind, 'points')
  assert.deepEqual(page.data.list[0], {
    id: 1, label: '消费得积分', store: '静安店', when: '2031-03-05 10:00', amount: '+120', plus: true, balance: '320',
  })
})

test('orders: lists paid and refunded orders with their items', async () => {
  const wx = withStore({
    'GET /wx/orders': () => ok([
      {
        id: 7, code: 'S1', biz_type: 'service', status: 'paid', store_name: '静安店',
        total_amount: 30000, discount_amount: 1500, paid_amount: 28500, paid_at: '2031-03-05T02:00:00Z',
        methods: 'wallet,wechat',
        items: [{ name: '全套 SPA', quantity: 1, amount: 26800 }, { name: '宠物香波', quantity: 2, amount: 3200 }],
      },
      {
        id: 6, code: 'S0', biz_type: 'retail', status: 'refunded', store_name: '静安店',
        total_amount: 8000, discount_amount: 0, paid_amount: 8000, paid_at: '2031-03-01T02:00:00Z',
        methods: 'cash', items: [{ name: '猫粮', quantity: 1, amount: 8000 }],
      },
    ]),
  })
  const page = loadPage('orders', wx)
  await page.onLoad()
  const [a, b] = page.data.list
  assert.equal(a.when, '2031-03-05 10:00')
  assert.equal(a.type, '服务')
  assert.equal(a.status, '已支付')
  assert.equal(a.discount, '¥15.00')
  assert.equal(a.paid, '¥285.00')
  assert.equal(a.methods, '储值 + 微信')
  assert.deepEqual(a.items[1], { key: 1, name: '宠物香波', quantity: 2, amount: '¥32.00' })
  assert.equal(b.status, '已退款')
  assert.equal(b.refunded, true)
  assert.equal(b.discount, '')
  assert.equal(page.data.hasMore, false)
})

test('orders: a failed page can be retried', async () => {
  let calls = 0
  const wx = withStore({
    'GET /wx/orders': () => (++calls === 1 ? [0] : ok([])),
  })
  const page = loadPage('orders', wx)
  await page.onLoad()
  assert.equal(page.data.error, '网络不太好，请稍后再试')
  await page.retry()
  assert.equal(page.data.error, '')
  assert.equal(page.data.list.length, 0)
})

test('member: binding a phone merges into the in-store member and reloads the card', async () => {
  let customer = 5
  const wx = withStore({
    'GET /wx/me': (r) => ok(r.header.Authorization === 'Bearer tok-2'
      ? { ...ME, wallet_balance: 88000 }
      : { ...ME, phone: '', wallet_balance: 0 }),
    'POST /wx/me/phone': (r) => {
      assert.deepEqual(r.data, { store_id: 3, code: 'c-123' })
      customer = 2
      return ok({ customer_id: 2, token: 'tok-2', merged: true, phone: '138****5678' })
    },
  })
  const page = loadPage('member', wx)
  await page.onShow()
  assert.equal(page.data.me.phone, '')

  // The customer declined the WeChat prompt: no request.
  await page.onPhone({ detail: { errMsg: 'getPhoneNumber:fail user deny' } })
  assert.equal(wx.log.toasts.at(-1), '需要授权手机号才能绑定')
  assert.ok(!wx.log.requests.some((r) => r.url.endsWith('/wx/me/phone')))

  await page.onPhone({ detail: { code: 'c-123' } })
  assert.equal(customer, 2)
  assert.equal(wx.log.toasts.at(-1), '已合并到店会员')
  assert.equal(page.data.card.wallet, '¥880.00')
  assert.equal(page.data.binding, false)
})

test('member: a phone bound to another WeChat user shows the server message', async () => {
  const wx = withStore({
    'GET /wx/me': () => ok({ ...ME, phone: '' }),
    'POST /wx/me/phone': () => fail(422, 42200, '该手机号已绑定其他微信，请到店处理'),
  })
  const page = loadPage('member', wx)
  await page.onShow()
  await page.onPhone({ detail: { code: 'c-1' } })
  assert.equal(wx.log.toasts.at(-1), '该手机号已绑定其他微信，请到店处理')
  assert.equal(page.data.binding, false)
})
