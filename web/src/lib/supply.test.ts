import { expect, test } from 'vitest'
import { describeSoldPerDay, describeSupply, formatRate } from './supply'

const sales = (sold: number, unknown: number, days = 7) => ({ days, sold, unknown, added: 0 })

test.each([
  ['a range', sales(70, 35), '10 to 15'],
  ['nothing unknown', sales(8400, 0), '1,200'],
  ['maybe none', sales(0, 3), '0 to 0.4'],
  ['ends that round the same', sales(700, 1), '100'],
  ['fewer days of data', sales(6, 0, 4), '1.5'],
])('describeSoldPerDay: %s', (_, s, want) => {
  expect(describeSoldPerDay(s)).toBe(want)
})

test.each([
  ['a range', 300, sales(70, 35), '20 to 30 days'],
  ['nothing unknown', 10, sales(70, 0), '1 day'],
  ['almost gone', 3, sales(70, 35), 'Under 1 day'],
  ['maybe none sell', 300, sales(0, 35), null],
  ['none for sale', 0, sales(70, 0), null],
])('describeSupply: %s', (_, units, s, want) => {
  expect(describeSupply(units, s)).toBe(want)
})

test.each([
  [0.142, '0.1'],
  [9.96, '10'],
  [1234.5, '1,235'],
])('formatRate(%d) is %s', (n, want) => {
  expect(formatRate(n)).toBe(want)
})
