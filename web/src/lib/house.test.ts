import { expect, test } from 'vitest'
import { FACTIONS, houseChoice, houseId, RULESETS } from './house'

test('every faction and ruleset has its own house, and the house leads back to them', () => {
  for (const ruleset of RULESETS) {
    for (const faction of FACTIONS) {
      expect(houseChoice(houseId({ faction, ruleset }))).toEqual({ faction, ruleset })
    }
  }
})

test('an unknown house has no choice', () => {
  expect(houseChoice(122)).toBeUndefined()
})
