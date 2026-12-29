// Every request the site makes. The API replaces the sample data here.
import * as sample from './sample'
import type { House, ItemDetail, ItemSummary } from './types'

export async function getHouses(): Promise<House[]> {
  return sample.houses
}

export async function searchItems(houseId: number, text: string): Promise<ItemSummary[]> {
  return sample.search(houseId, text)
}

// Null when there's no such item.
export async function getItem(houseId: number, itemId: number): Promise<ItemDetail | null> {
  return sample.item(houseId, itemId)
}
