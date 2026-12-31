import { expect, test } from 'vitest'
import { describeChance, describeDrop } from './drops'

test.each([
  [{ name: 'Great Goretusk', zone: 'Redridge Mountains', how: 'skinning' }, 'Great Goretusk (Redridge Mountains, skinning)'],
  [{ name: 'Fishing', zone: 'Stranglethorn Vale' }, 'Fishing (Stranglethorn Vale)'],
  [{ name: 'Thick-shelled Clam' }, 'Thick-shelled Clam'],
])('describeDrop %#', (place, want) => {
  expect(describeDrop({ ...place, seen: 1, looted: 1 })).toBe(want)
})

test.each([
  [17, 33, '52% of 33 loots'],
  [3, 1200, 'Under 1% of 1,200 loots'],
  [20, 20, '100% of 20 loots'],
  [2, 19, '2 of 19 loots'], // too few for a percentage
  [1, 1, '1 of 1 loot'],
])('describeChance: %i in %i', (seen, looted, want) => {
  expect(describeChance({ name: 'Mob', seen, looted })).toBe(want)
})
