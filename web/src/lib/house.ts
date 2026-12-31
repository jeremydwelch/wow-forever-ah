// Which auction house is which. Blizzard's API doesn't say, so the owner's table is kept here.

import type { Side } from '../api/types'

const KEY = 'house'
const DEFAULT_HOUSE = 114 // Normal, Horde

export const FACTIONS = ['Alliance', 'Horde', 'Blackwater'] as const
export const RULESETS = ['Normal', 'PvP', 'RP', 'RP PvP', 'Hardcore'] as const

export type Faction = (typeof FACTIONS)[number]
export type Ruleset = (typeof RULESETS)[number]

export interface Choice {
  faction: Faction
  ruleset: Ruleset
}

const HOUSES: Record<Ruleset, Record<Faction, number>> = {
  Normal: { Alliance: 111, Horde: 114, Blackwater: 117 },
  PvP: { Alliance: 110, Horde: 113, Blackwater: 116 },
  RP: { Alliance: 119, Horde: 120, Blackwater: 121 },
  'RP PvP': { Alliance: 123, Horde: 124, Blackwater: 125 },
  Hardcore: { Alliance: 112, Horde: 115, Blackwater: 118 },
}

export function houseId({ faction, ruleset }: Choice): number {
  return HOUSES[ruleset][faction]
}

// Undefined for a house that isn't in the table, such as a mistyped address.
export function houseChoice(id: number): Choice | undefined {
  return RULESETS.flatMap((ruleset) => FACTIONS.map((faction) => ({ faction, ruleset }))).find((c) => houseId(c) === id)
}

// The side a house's players are on. Undefined for Blackwater, where both sides trade.
export function houseSide(id: number): Side | undefined {
  const faction = houseChoice(id)?.faction
  return faction === 'Blackwater' ? undefined : faction
}

export function savedHouse(): number {
  return Number(localStorage.getItem(KEY)) || DEFAULT_HOUSE
}

export function saveHouse(id: number): void {
  localStorage.setItem(KEY, String(id))
}
