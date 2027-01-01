import { expect, test } from 'vitest'
import { buy, unitsAhead } from './depth'

const steps = [
  { price: 10, units: 5 },
  { price: 12, units: 20 },
  { price: 30, units: 1 },
]
const fifty = Array.from({ length: 50 }, (_, i) => ({ price: i + 1, units: 2 }))

test.each([
  ['part of the first step', 3, { cost: 30, next: 10 }],
  ['all of the first step', 5, { cost: 50, next: 12 }],
  ['into the second step', 8, { cost: 86, next: 12 }],
  ['everything', 26, { cost: 320, next: null }],
  ['more than is listed', 27, null],
])('buy %s', (_, units, want) => {
  expect(buy(steps, units)).toEqual(want)
})

test('nothing listed', () => {
  expect(buy([], 1)).toBeNull()
  expect(unitsAhead([], 5)).toEqual({ cheaper: 0, same: 0, more: false })
})

test.each([
  ['below all', steps, 9, { cheaper: 0, same: 0, more: false }],
  ['at a step', steps, 12, { cheaper: 5, same: 20, more: false }],
  ['above all', steps, 99, { cheaper: 26, same: 0, more: false }],
  ['at the last of 50 steps', fifty, 50, { cheaper: 98, same: 2, more: false }],
  ['above 50 steps', fifty, 51, { cheaper: 100, same: 0, more: true }],
])('unitsAhead %s', (_, ladder, price, want) => {
  expect(unitsAhead(ladder, price)).toEqual(want)
})
