import { expect, test } from 'vitest'
import { formatAge, formatEvery, formatMoney, formatShare, parseMoney } from './format'

test.each([
  [0, '0c'],
  [7, '7c'],
  [105, '1s 5c'],
  [-10_203, '−1g 2s 3c'],
  [10_000, '1g'],
  [1_234_567, '123g 45s 67c'],
  [12_345_678_00, '123,456g 78s'],
])('formatMoney(%i) is %s', (copper, want) => {
  expect(formatMoney(copper)).toBe(want)
})

test.each([
  [5, '5 min ago'],
  [90, '2 h ago'],
  [60 * 72, '3 days ago'],
])('%i minutes is %s', (minutes, want) => {
  expect(formatAge(0, minutes * 60_000)).toBe(want)
})

test.each([
  [10, 'every 10 minutes'],
  [60, 'every hour'],
  [2820, 'every 47 hours'],
])('once per %i minutes is %s', (minutes, want) => {
  expect(formatEvery(minutes)).toBe(want)
})

test.each([
  [28.33, '28.3c'],
  [-0.04, '0c'],
  [99.96, '1s'],
  [156.67, '1s 57c'],
])('formatShare(%d) is %s', (copper, want) => {
  expect(formatShare(copper)).toBe(want)
})

test.each([
  ['12g 3s 4c', 120_304],
  ['1,200G', 12_000_000],
  ['120s', 12_000],
  ['5c', 5],
  ['12', null], // gold or copper?
  ['3c 1g', null],
  ['', null],
])('parseMoney(%j) is %s', (text, want) => {
  expect(parseMoney(text)).toBe(want)
})
