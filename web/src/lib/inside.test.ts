import { expect, test } from 'vitest'
import type { InsideItem } from '../api/types'
import { describeFound, describeInside } from './inside'

const pearl: InsideItem = { id: 1, name: 'Pearl', quality: 'UNCOMMON', iconUrl: null, seen: 26, units: 26, each: 950, adds: 79.94, vendor: false, asking: false }

test('describeInside gives a worth only when enough were opened', () => {
  const inside = { coins: 0, each: 1234.5, items: [], others: 0 }
  expect(describeInside({ ...inside, opened: 309 })).toBe("Or open it: what's inside sells for about 12s 35c, going by 309 that players opened. Each amount is what the item adds to that.")
  expect(describeInside({ ...inside, opened: 19 })).toBe('Or open it. We only know of 19 that players opened: too few to say what one is worth.')
})

test.each([
  [pearl, 'In 26 of 309. 9s 50c each, at auction'],
  [{ ...pearl, asking: true }, 'In 26 of 309. 9s 50c each, asked at auction'],
  [{ ...pearl, each: 12, vendor: true }, 'In 26 of 309. 12c each, to a vendor'],
  [{ ...pearl, units: 67 }, 'In 26 of 309, about 2.6 at a time. 9s 50c each, at auction'],
  [{ ...pearl, each: null }, 'In 26 of 309. No price'],
])('describeFound %#', (item, want) => {
  expect(describeFound(item, 309)).toBe(want)
})
