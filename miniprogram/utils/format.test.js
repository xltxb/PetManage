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
