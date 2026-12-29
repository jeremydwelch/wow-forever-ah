import type { House } from '../api/types'

const KEY = 'house'
const DEFAULT_HOUSE = 114 // Normal, Horde

export function savedHouse(): number {
  return Number(localStorage.getItem(KEY)) || DEFAULT_HOUSE
}

export function saveHouse(id: number): void {
  localStorage.setItem(KEY, String(id))
}

export function houseLabel(house: House): string {
  return house.ruleset ? `${house.ruleset}, ${house.faction}` : `${house.faction}, house ${house.id}`
}
