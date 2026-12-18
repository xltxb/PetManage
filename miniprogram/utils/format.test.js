// Run: node --test miniprogram/utils/format.test.js
const test = require('node:test')
const assert = require('node:assert/strict')
const f = require('./format')

test('money', () => {
  assert.equal(f.money(26800), '¥268.00')
  assert.equal(f.money(5), '¥0.05')
  assert.equal(f.money(undefined), '¥0.00')
})

test('dayTabs use Beijing dates whatever the phone zone', () => {
  // 2031-03-04 17:30 UTC is already 2031-03-05 01:30 in Beijing.
  const tabs = f.dayTabs(Date.UTC(2031, 2, 4, 17, 30), 3)
  assert.deepEqual(tabs, [
    { date: '2031-03-05', title: '今天', sub: '3/5' },
    { date: '2031-03-06', title: '明天', sub: '3/6' },
    { date: '2031-03-07', title: '周五', sub: '3/7' },
  ])
})

test('dateTime in store time', () => {
  assert.equal(f.dateTime('2031-03-05T02:00:00Z'), '3月5日 周三 10:00')
})

test('status and cancel rules', () => {
  assert.equal(f.statusLabel('pending'), '待到店')
  assert.equal(f.statusLabel('cancelled'), '已取消')
  assert.equal(f.canCancel({ status: 'pending' }), true)
  assert.equal(f.canCancel({ status: 'arrived' }), false)
})

test('petError', () => {
  assert.equal(f.petError({ name: ' ', species: 1 }), '请填写宠物名字')
  assert.equal(f.petError({ name: '豆豆', species: 0 }), '请选择宠物种类')
  assert.equal(f.petError({ name: '豆豆', species: 2 }), '')
  assert.equal(f.speciesLabel(2), '猫咪')
})

test('ledger and order labels', () => {
  assert.equal(f.signedMoney(50000), '+¥500.00')
  assert.equal(f.signedMoney(-12000), '-¥120.00')
  assert.equal(f.signedPoints(120), '+120')
  assert.equal(f.signedPoints(-50), '-50')
  assert.equal(f.ledgerLabel('wallet', 'recharge'), '充值')
  assert.equal(f.ledgerLabel('points', 'earn'), '消费得积分')
  assert.equal(f.ledgerLabel('wallet', 'merge'), '合并小程序账户')
  assert.equal(f.dateMinute('2031-03-04T17:30:00Z'), '2031-03-05 01:30')
  assert.equal(f.orderStatusLabel('refunded'), '已退款')
  assert.equal(f.bizTypeLabel('boarding'), '寄养')
  assert.equal(f.methodsLabel('wallet,wechat'), '储值 + 微信')
  assert.equal(f.methodsLabel(''), '')
})

test('discount and tier progress', () => {
  assert.equal(f.discountLabel(100), '无折扣')
  assert.equal(f.discountLabel(90), '9 折')
  assert.equal(f.discountLabel(95), '9.5 折')
  const silver = { name: '银卡', min_total_spend: 100000 }
  const gold = { name: '金卡', min_total_spend: 300000 }
  assert.deepEqual(f.tierProgress({ tier: silver, next_tier: gold, total_spend: 180000 }),
    { percent: 40, gapText: '再消费 ¥1200.00 升级金卡' })
  assert.equal(f.tierProgress({ tier: gold, next_tier: null, total_spend: 500000 }), null)
  // Spend already past the threshold (upgrade pending) caps at 100%.
  assert.equal(f.tierProgress({ tier: silver, next_tier: gold, total_spend: 400000 }).percent, 100)
})
