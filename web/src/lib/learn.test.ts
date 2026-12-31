import { expect, test } from 'vitest'
import type { RecipeSource } from '../api/types'
import { describeLearnFrom } from './learn'

test.each<[string, RecipeSource[], string]>([
  ['not known', [], ''],
  ['a trainer', [{ kind: 'trainer' }], 'from a trainer'],
  ['known from the start', [{ kind: 'profession' }], 'comes with the profession'],
  ['two ways', [{ kind: 'quest' }, { kind: 'drop' }], 'from a quest or from a drop'],
  ['a vendor on one side', [{ kind: 'vendor', faction: 'Alliance' }], 'from an Alliance vendor'],
  [
    'a vendor that wants a currency and holds a few',
    [{ kind: 'vendor', faction: 'Horde', cost: "Merchant's Favor", limited: true }],
    "from a Horde vendor (for Merchant's Favor, limited stock)",
  ],
])('describeLearnFrom: %s', (_, sources, want) => {
  expect(describeLearnFrom(sources)).toBe(want)
})
