import { expect, test } from 'vitest'
import type { Source } from '../api/types'
import { describeBest, waysToGet } from './sources'

const recipe = (cost: number, makes = 1): Source => ({
  recipeId: cost, profession: 'Tailoring', makes, varies: false, cost, reagents: [], cooldown: null, skill: null, learnFrom: [],
})
const sources = (recipes: Source[], vendorPrice: number | null = null) => ({ recipes, vendorPrice, unpriced: 0, drops: { from: [], more: 0 } })

test.each([
  ['making is cheaper', sources([recipe(40)]), 47, ['craft', 'auction'], 'Make it, and save 7c'],
  ['buying is cheaper', sources([recipe(60)]), 47, ['auction', 'craft'], 'Buy it at auction, and save 13c'],
  ['several made at once, rounded up', sources([recipe(50, 3)]), 20, ['craft', 'auction'], 'Make it, and save 3c'],
  ['another recipe is not what it saves on', sources([recipe(40), recipe(41)]), 47, ['craft', 'craft', 'auction'], 'Make it, and save 7c'],
  ['the same price', sources([recipe(47)]), 47, ['craft', 'auction'], 'Make it'],
  ['none at auction', sources([recipe(40)]), null, ['craft'], 'Make it'],
  ['from a vendor', sources([], 10), 13, ['vendor', 'auction'], 'Buy it from a vendor, and save 3c'],
  ['no way', sources([]), null, [], "It can't be bought or made right now"],
])('%s', (_, from, low, kinds, headline) => {
  const ways = waysToGet(from, low)
  expect(ways.map((way) => way.kind)).toEqual(kinds)
  expect(describeBest(ways)).toBe(headline)
})
