import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  dateOnlyValue, formatDateOnly, formatStoreDate, formatStoreDateTime, formatStoreTime,
  storeDate, storeNow, storeTimestamp,
} from './storeTime.ts'

// 2030-01-06 18:30 UTC is 2030-01-07 02:30 in Asia/Shanghai: the UTC date is
// a day behind, which is exactly when a UTC "today" goes wrong.
const earlyMorning = new Date('2030-01-06T18:30:00Z')

test('storeNow reads the clock in the store time zone', () => {
  assert.deepEqual(storeNow(earlyMorning), { date: '2030-01-07', time: '02:30' })
})

test('storeDate is the store day, and shifts by days and years', () => {
  assert.equal(storeDate({}, earlyMorning), '2030-01-07')
  assert.equal(storeDate({ days: 1 }, earlyMorning), '2030-01-08')
  assert.equal(storeDate({ days: -7 }, earlyMorning), '2029-12-31')
  assert.equal(storeDate({ years: -1 }, earlyMorning), '2029-01-07')
})

test('storeTimestamp is store-local time with the store offset', () => {
  const ts = storeTimestamp('2030-01-07', '09:00')
  assert.equal(ts, '2030-01-07T09:00:00+08:00')
  assert.equal(new Date(ts).toISOString(), '2030-01-07T01:00:00.000Z')
})

test('timestamps are shown in store time', () => {
  // 16:30 UTC is 00:30 the next day in Shanghai.
  assert.equal(formatStoreTime('2026-12-16T16:30:00Z'), '12/17 00:30')
  assert.equal(formatStoreDate('2026-12-16T16:30:00Z'), '2026/12/17')
  assert.equal(formatStoreDateTime('2026-12-16T16:30:00Z'), '2026/12/17 00:30:00')
  assert.equal(formatStoreDate(null), '-')
  assert.equal(formatStoreDateTime(undefined), '-')
})

test('date-only values keep their day', () => {
  assert.equal(formatDateOnly('2020-05-01T00:00:00Z'), '2020/5/1')
  assert.equal(formatDateOnly(''), '-')
  assert.equal(dateOnlyValue('2020-05-01'), '2020-05-01T00:00:00Z')
  assert.equal(formatDateOnly(dateOnlyValue('2020-05-01')), '2020/5/1')
})
