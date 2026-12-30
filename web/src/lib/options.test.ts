import { expect, test } from 'vitest'
import type { CraftStep, ItemBase, Option } from '../api/types'
import { bestOption, firstOptions, optionKey, parseIds, stepSums, ticksToShow, toggle } from './options'

const item = (id: number, name = `Item ${id}`): ItemBase => ({ id, name, quality: 'COMMON', iconUrl: null })
const step = (recipeId: number, uses: number, makes: number, cost = 0): CraftStep => ({
  recipeId, profession: 'Tailoring', product: item(recipeId * 10), uses, makes, varies: false, cooldown: null, skill: null,
  others: cost ? [{ ...item(1), units: 1, vendorUnits: 1, cost, have: false }] : [],
})
const option = (each: number, crafts: CraftStep[] = [], more: Partial<Option> = {}): Option => ({
  each, crafts, vendor: false, salePrice: each, afterCut: each, asking: false, sold: 1, ...more,
})

test('only IDs are read', () => {
  expect(parseIds('30,2,x,,-1,2.5,2')).toEqual([2, 30])
  expect(parseIds(null)).toEqual([])
})

test('a tick can be taken back', () => {
  expect(toggle([5], 3)).toEqual([3, 5])
  expect(toggle([3, 5], 5)).toEqual([3])
})

test('selling the item itself is always shown', () => {
  const crafts = [1, 2, 3, 4, 5, 6].map((id) => option(100 - id, [step(id, 1, 1)]))
  const options = [...crafts, option(9), option(8, [], { vendor: true })]
  expect(firstOptions(options).map(optionKey)).toEqual(['1', '2', '3', '4', '5', 'auction', 'vendor'])
})

test.each([
  ['the first', [option(9), option(8)], 9],
  ['not an asking price', [option(9, [], { asking: true })], undefined],
  ['not a loss', [option(-1)], undefined],
  ['nothing to do', [], undefined],
])('recommends %s', (_, options, each) => {
  expect(bestOption(options)?.each).toBe(each)
})

test('an option that uses a ticked reagent is always shown', () => {
  const crafts = [1, 2, 3, 4, 5, 6, 7].map((id) => option(100 - id, [step(id, 1, 1, 10)]))
  crafts[6]!.crafts[0]!.others[0]!.have = true
  expect(firstOptions(crafts).map(optionKey)).toEqual(['1', '2', '3', '4', '5', '7'])
})

test('ticked reagents stay, and those in no option only show in a search', () => {
  const reagent = (id: number, name: string, uses: number) => ({ ...item(id, name), uses })
  const reagents = [reagent(1, 'Bauxite', 2), reagent(2, 'Light Leather', 1), reagent(3, 'Pearl', 1), reagent(4, 'Heavy Leather', 0)]
  expect(ticksToShow(reagents, [], '').map((r) => r.id)).toEqual([1, 2, 3])
  expect(ticksToShow(reagents, [3], 'LEA').map((r) => r.id)).toEqual([2, 3, 4])
  const many = Array.from({ length: 20 }, (_, i) => reagent(i + 1, `Item ${i}`, 1))
  expect(ticksToShow(many, [20], '').map((r) => r.id)).toEqual([1, 2, 3, 4, 5, 6, 7, 8, 20])
})

test('a chain is worth what its last step earns', () => {
  // Two cloth make a bolt; three bolts and 30 of thread make a bag, which sells for 200.
  const sums = stepSums(item(7), option(28.33, [step(1, 2, 1), step(2, 3, 1, 30)], { afterCut: 200 }))
  expect(sums.map((s) => s.from.id)).toEqual([7, 10])
  expect(sums[1]).toMatchObject({ earned: 200, left: 170 })
  expect(sums[0]!.earned).toBeCloseTo(56.67)
  expect(sums[0]!.each).toBeCloseTo(28.33)
})
