import { expect, test } from 'vitest'
import { templateOf } from './template'

test.each([
  ['Weapon', 'gear'],
  ['Armor', 'gear'],
  ['Recipe', 'recipe'],
  ['Trade Goods', 'material'],
  ['Container', 'material'],
])('templateOf %s', (itemClass, want) => {
  expect(templateOf(itemClass)).toBe(want)
})
