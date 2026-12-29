import type { House } from '../api/types'

// The house picker's names, order and choices are all decided here.

const KEY = 'house'
const DEFAULT_HOUSE = 114 // Normal, Horde

const RULESETS: Record<number, string> = { 1: 'PvP', 2: 'Normal', 3: 'Roleplay', 15: 'Roleplay PvP' }

export function savedHouse(): number {
  return Number(localStorage.getItem(KEY)) || DEFAULT_HOUSE
}

export function saveHouse(id: number): void {
  localStorage.setItem(KEY, String(id))
}

export function houseLabel(house: House): string {
  const faction = house.faction ?? 'Unknown'
  const ruleset = house.rulesetId === null ? undefined : RULESETS[house.rulesetId]
  return ruleset ? `${ruleset}, ${faction}` : `${faction}, house ${house.id}`
}

// Houses with a known ruleset first.
export function sortHouses(houses: House[]): House[] {
  return houses.toSorted((a, b) => Number(a.rulesetId === null) - Number(b.rulesetId === null) || a.id - b.id)
}
