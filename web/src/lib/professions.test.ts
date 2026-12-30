import { expect, test } from 'vitest'
import { describeProfessions } from './professions'

test.each([
  [[], 'all professions'],
  [[2], 'Alchemy, Mining'],
  [[1, 2, 3], 'no professions'],
])('without %j, it says %s', (without, want) => {
  const professions = ['Alchemy', 'Engineering', 'Mining'].map((name, i) => ({ id: i + 1, name, recipes: 1 }))
  expect(describeProfessions(professions, without)).toBe(want)
})
