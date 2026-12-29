// Every request the site makes.
import type { House, ItemDetail, ItemSummary } from './types'

// The answer as JSON, or null if the API says there's no such thing.
async function get<T>(path: string, signal: AbortSignal): Promise<T | null> {
  const response = await fetch(path, { signal })
  if (response.status === 404) return null
  if (!response.ok) throw new Error(`${path}: HTTP ${response.status}`)
  return response.json()
}

export async function getHouses(signal: AbortSignal): Promise<House[]> {
  return (await get<House[]>('/api/houses', signal)) ?? []
}

export async function searchItems(houseId: string, text: string, signal: AbortSignal): Promise<ItemSummary[]> {
  const query = new URLSearchParams({ search: text })
  return (await get<ItemSummary[]>(`/api/houses/${houseId}/items?${query}`, signal)) ?? []
}

export function getItem(houseId: string, itemId: string, signal: AbortSignal): Promise<ItemDetail | null> {
  return get(`/api/houses/${houseId}/items/${itemId}`, signal)
}
