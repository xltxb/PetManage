import { test } from 'node:test'
import assert from 'node:assert/strict'
import { bookableStarts } from './slots.ts'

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
