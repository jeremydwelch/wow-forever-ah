import { expect, test } from 'vitest'
import type { RecipeSource } from '../api/types'
import { describeLearnFrom, describePlaces } from './learn'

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

const sources: RecipeSource[] = [
  { kind: 'profession' },
  {
    kind: 'trainer',
    places: [
      { name: 'Dannelor', zone: 'Darnassus', faction: 'Alliance' },
      { name: 'Arnok', zone: 'Orgrimmar', faction: 'Horde' },
      { name: 'Melasa Fairmend', zone: 'Zephras Isle' },
    ],
  },
  { kind: 'vendor', places: [{ name: 'Drac Roughcut', zone: 'Loch Modan', faction: 'Alliance' }] },
  { kind: 'drop', places: [{ name: 'Strong Iron Lockbox' }] },
]

test.each<[string, 'Alliance' | 'Horde' | undefined, string[]]>([
  [
    "leaves out the other side's places, and a source that has no others",
    'Horde',
    ['Trainers: Arnok (Orgrimmar), Melasa Fairmend (Zephras Isle)', 'Drops from: Strong Iron Lockbox'],
  ],
  [
    'lists every place with its side when there is no side',
    undefined,
    [
      'Trainers: Dannelor (Darnassus, Alliance), Arnok (Orgrimmar, Horde), Melasa Fairmend (Zephras Isle)',
      'Vendors: Drac Roughcut (Loch Modan, Alliance)',
      'Drops from: Strong Iron Lockbox',
    ],
  ],
])('describePlaces %s', (_, side, want) => {
  expect(describePlaces(sources, side)).toEqual(want)
})
