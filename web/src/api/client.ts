// Every request the site makes.
import type { Crafts, Flips, House, HouseUpdate, ItemDetail, ItemSummary, Options, Profession, Sources, Tooltip, VendorDeals } from './types'

// The visitor hasn't given the site's password, or it has changed.
export class PasswordNeeded extends Error {}

// The answer as JSON, or null if the API says there's no such thing.
async function get<T>(path: string, signal: AbortSignal): Promise<T | null> {
  const response = await fetch(path, { signal })
  if (response.status === 404) return null
  if (response.status === 401) throw new PasswordNeeded()
  if (!response.ok) throw new Error(`${path}: HTTP ${response.status}`)
  return response.json()
}

export async function getHouses(signal: AbortSignal): Promise<House[]> {
  return (await get<House[]>('/api/houses', signal)) ?? []
}

// Houses with nothing listed are left out.
export async function getStatus(signal: AbortSignal): Promise<HouseUpdate[]> {
  return (await get<HouseUpdate[]>('/api/status', signal)) ?? []
}

export async function searchItems(houseId: string, text: string, signal: AbortSignal): Promise<ItemSummary[]> {
  const query = new URLSearchParams({ search: text })
  return (await get<ItemSummary[]>(`/api/houses/${houseId}/items?${query}`, signal)) ?? []
}

export function getItem(houseId: string, itemId: string, signal: AbortSignal): Promise<ItemDetail | null> {
  return get(`/api/houses/${houseId}/items/${itemId}`, signal)
}

export function getSources(houseId: string, itemId: number, signal: AbortSignal): Promise<Sources | null> {
  return get(`/api/houses/${houseId}/items/${itemId}/sources`, signal)
}

interface OptionsChoice {
  have: number[] // reagents to count as free
  without: number[] // professions to leave out
}

export function getOptions(houseId: string, itemId: number, choice: OptionsChoice, signal: AbortSignal): Promise<Options | null> {
  const { have, without } = choice
  return get(`/api/houses/${houseId}/items/${itemId}/options?have=${have.join(',')}&without=${without.join(',')}`, signal)
}

export function getVendorDeals(houseId: string, signal: AbortSignal): Promise<VendorDeals | null> {
  return get(`/api/houses/${houseId}/vendor-deals`, signal)
}

export function getFlips(houseId: string, signal: AbortSignal): Promise<Flips | null> {
  return get(`/api/houses/${houseId}/flips`, signal)
}

export function getTooltip(itemId: number, signal: AbortSignal): Promise<Tooltip | null> {
  return get(`/api/items/${itemId}/tooltip`, signal)
}

export async function getProfessions(signal: AbortSignal): Promise<Profession[]> {
  return (await get<Profession[]>('/api/professions', signal)) ?? []
}

export function getCrafts(houseId: string, professionId: number, signal: AbortSignal): Promise<Crafts | null> {
  return get(`/api/houses/${houseId}/professions/${professionId}/crafts`, signal)
}

// Whether the password was right. If so, the browser now has a cookie that
// gets it past the password.
export async function logIn(password: string): Promise<boolean> {
  const response = await fetch('/api/login', { method: 'POST', body: JSON.stringify({ password }) })
  if (response.status === 401) return false
  if (!response.ok) throw new Error(`/api/login: HTTP ${response.status}`)
  return true
}
