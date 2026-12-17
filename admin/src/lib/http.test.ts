import { test } from 'node:test'
import assert from 'node:assert/strict'
import { centsToYuanInput, yuanToCents } from './http.ts'

test('yuanToCents converts typed yuan to whole cents', () => {
  assert.equal(yuanToCents('88'), 8800)
  assert.equal(yuanToCents('12.5'), 1250)
  assert.equal(yuanToCents('0.1'), 10)
  // Floating point: 1.15 * 100 is 114.99999...; rounding keeps the cent.
  assert.equal(yuanToCents('1.15'), 115)
  assert.equal(yuanToCents('-3'), -300)
})

test('yuanToCents rejects empty or non-numeric input', () => {
  assert.ok(Number.isNaN(yuanToCents('')))
  assert.ok(Number.isNaN(yuanToCents('  ')))
  assert.ok(Number.isNaN(yuanToCents('abc')))
})

test('centsToYuanInput is a plain number for an input', () => {
  assert.equal(centsToYuanInput(8800), '88')
  assert.equal(centsToYuanInput(1250), '12.5')
  assert.equal(yuanToCents(centsToYuanInput(12345)), 12345)
})
