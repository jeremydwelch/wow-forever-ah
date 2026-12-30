import { expect, test } from 'vitest'
import { placeLeft, placeTop } from './place'

test.each([
  ['below', { top: 100, bottom: 160 }, 300, 164],
  ['above when below is cut off', { top: 700, bottom: 760 }, 300, 396],
  ['as low as fits when neither side has room', { top: 300, bottom: 360 }, 500, 300],
  ['at the top when taller than the window', { top: 300, bottom: 360 }, 900, 0],
])('%s', (_, anchor, height, want) => {
  expect(placeTop(anchor, height, 800)).toBe(want)
})

test.each([
  ['in line with the anchor', 100, 100],
  ['further left when cut off', 700, 460],
])('%s', (_, anchorLeft, want) => {
  expect(placeLeft(anchorLeft, 320, 800)).toBe(want)
})

test('at the left edge when wider than the window', () => {
  expect(placeLeft(100, 320, 300)).toBe(0)
})
