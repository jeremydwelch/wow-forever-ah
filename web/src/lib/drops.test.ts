import { expect, test } from 'vitest'
import type { DropKind } from '../api/types'
import { describeChance, describeDrop, groupDrops } from './drops'

test.each([
  [{ name: 'Great Goretusk', zone: 'Redridge Mountains', how: 'skinning' }, 'Great Goretusk (Redridge Mountains, skinning)'],
  [{ name: 'Fishing', zone: 'Stranglethorn Vale' }, 'Fishing (Stranglethorn Vale)'],
  [{ name: 'Thick-shelled Clam' }, 'Thick-shelled Clam'],
])('describeDrop %#', (place, want) => {
  expect(describeDrop({ ...place, kind: 'mob', seen: 1, looted: 1 })).toBe(want)
})

test.each([
  [17, 33, '52% of 33 loots'],
  [3, 1200, 'Under 1% of 1,200 loots'],
  [20, 20, '100% of 20 loots'],
  [2, 19, '2 of 19 loots'], // too few for a percentage
  [1, 1, '1 of 1 loot'],
])('describeChance: %i in %i', (seen, looted, want) => {
  expect(describeChance({ name: 'Mob', kind: 'mob', seen, looted })).toBe(want)
})

test('groupDrops puts the kind of the best drop first', () => {
  const drop = (name: string, kind: DropKind) => ({ name, kind, seen: 1, looted: 1 })
  const groups = groupDrops([drop('Vein', 'gather'), drop('Kobold', 'mob'), drop('Deposit', 'gather')])
  expect(groups.map(({ kind, drops }) => [kind, drops.map((d) => d.name)])).toEqual([
    ['gather', ['Vein', 'Deposit']],
    ['mob', ['Kobold']],
  ])
})
