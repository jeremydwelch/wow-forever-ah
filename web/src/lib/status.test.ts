import { expect, test } from 'vitest'
import { isLate } from './status'

test.each([
  [90, false],
  [121, true],
])('prices %i minutes old are late: %s', (minutes, want) => {
  expect(isLate(0, minutes * 60_000)).toBe(want)
})
