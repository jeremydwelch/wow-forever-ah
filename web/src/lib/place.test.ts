import { expect, test } from 'vitest'
import { placeTop } from './place'

test.each([
  ['below', { top: 100, bottom: 160 }, 300, 164],
  ['above when below is cut off', { top: 700, bottom: 760 }, 300, 396],
  ['as low as fits when neither side has room', { top: 300, bottom: 360 }, 500, 300],
  ['at the top when taller than the window', { top: 300, bottom: 360 }, 900, 0],
])('%s', (_, anchor, height, want) => {
  expect(placeTop(anchor, height, 800)).toBe(want)
})
