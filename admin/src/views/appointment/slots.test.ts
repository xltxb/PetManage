import { test } from 'node:test'
import assert from 'node:assert/strict'
import { bookableStarts, formatStoreTime, storeNow, storeTimestamp } from './slots.ts'

const day = ['09:00-09:30', '09:30-10:00', '10:00-10:30', '11:00-11:30', '11:30-12:00']
const otherDay = { date: '2000-01-01', time: '00:00' }

test('a 30-minute service fits in every free slot', () => {
  assert.deepEqual(bookableStarts(day, 30, '2030-01-07', otherDay), ['09:00', '09:30', '10:00', '11:00', '11:30'])
})

test('a longer service needs consecutive free slots', () => {
  // 60 minutes: 10:00 is followed by a booked 10:30, 11:30 by closing time.
  assert.deepEqual(bookableStarts(day, 60, '2030-01-07', otherDay), ['09:00', '09:30', '11:00'])
  // 90 minutes only fits from 09:00.
  assert.deepEqual(bookableStarts(day, 90, '2030-01-07', otherDay), ['09:00'])
  // 45 minutes rounds up to two slots.
  assert.deepEqual(bookableStarts(day, 45, '2030-01-07', otherDay), ['09:00', '09:30', '11:00'])
})

test('past start times are dropped on the current store day only', () => {
  const now = { date: '2030-01-07', time: '09:40' }
  assert.deepEqual(bookableStarts(day, 30, '2030-01-07', now), ['10:00', '11:00', '11:30'])
  assert.deepEqual(bookableStarts(day, 30, '2030-01-08', now), ['09:00', '09:30', '10:00', '11:00', '11:30'])
})

test('no free slots means no start times', () => {
  assert.deepEqual(bookableStarts([], 30, '2030-01-07', otherDay), [])
})

test('storeNow reads the clock in the store time zone', () => {
  // 2030-01-06 18:30 UTC is 2030-01-07 02:30 in Asia/Shanghai.
  assert.deepEqual(storeNow(new Date('2030-01-06T18:30:00Z')), { date: '2030-01-07', time: '02:30' })
})

test('storeTimestamp is store-local time with the store offset', () => {
  const ts = storeTimestamp('2030-01-07', '10:30')
  assert.equal(ts, '2030-01-07T10:30:00+08:00')
  assert.equal(new Date(ts).toISOString(), '2030-01-07T02:30:00.000Z')
})

test('formatStoreTime shows store-local time whatever the machine time zone', () => {
  // 01:30 UTC is 09:30 in Asia/Shanghai; 16:30 UTC is 00:30 the next day there.
  assert.equal(formatStoreTime('2026-12-16T01:30:00Z'), '12/16 09:30')
  assert.equal(formatStoreTime('2026-12-16T16:30:00Z'), '12/17 00:30')
})
