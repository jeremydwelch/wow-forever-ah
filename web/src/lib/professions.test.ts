import { expect, test } from 'vitest'
import { describeProfessions, splitProfessions } from './professions'

const professions = ['Alchemy', 'Engineering', 'Mining'].map((name, i) => ({ id: i + 1, name, recipes: 1 }))

test.each([
  [[], 'all professions'],
  [[2], 'Alchemy, Mining'],
  [[1, 2, 3], 'no professions'],
])('without %j, it says %s', (without, want) => {
  expect(describeProfessions(professions, without)).toBe(want)
})

test.each([
  [[], [1, 2, 3], []],
  [[1], [2, 3], [1]],
  [[1, 2, 3], [1, 2, 3], []],
  [[99], [1, 2, 3], []], // a profession that's gone
])('without %j, %j are mine and %j are not', (without, mine, others) => {
  const split = splitProfessions(professions, without)
  expect(split.mine.map((p) => p.id)).toEqual(mine)
  expect(split.others.map((p) => p.id)).toEqual(others)
})
