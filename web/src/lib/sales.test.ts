import { expect, test } from 'vitest'
import { describeDemand } from './sales'

const demand = { asking: false, sells: 1250, confidence: 'high', soldDays: 14, salesDays: 14 } as const

test.each([
  [demand, 'Sells 1,250 a day, high confidence'],
  [{ ...demand, sells: 0, soldDays: 3 }, 'Sold for this much on 3 of the last 14 days'],
  [{ ...demand, sells: null, soldDays: 0, salesDays: 0 }, 'Too few days of sales to say how many sell'],
  [{ ...demand, sells: 0, asking: true, soldDays: 0 }, 'No recent sales, so this uses the asking price'],
])('describes demand', (craft, text) => {
  expect(describeDemand(craft)).toBe(text)
})
