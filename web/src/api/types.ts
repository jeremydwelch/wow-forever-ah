// What the API returns. Prices are copper per unit. A price is null when
// nothing for sale has a buyout.

export interface House {
  id: number
  faction: string
  ruleset: string | null // null until someone confirms it in game
}

export interface ItemBase {
  id: number
  name: string
  quality: string // COMMON, UNCOMMON, RARE, ...
  iconUrl: string | null
}

export interface ItemSummary extends ItemBase {
  low: number | null
  units: number
  trend: (number | null)[] // lowest price each day, oldest first; null = none listed
}

export interface LadderStep {
  price: number
  units: number
}

export interface HistoryPoint {
  at: string // a time for hourly history, YYYY-MM-DD for daily
  low: number | null
  units: number
}

export interface Variant {
  key: string // '' for an item without bonus stats
  low: number | null // now
  median: number | null
  units: number
  listings: number
  ladder: LadderStep[] // cheapest first
  history: HistoryPoint[] // oldest first
}

export interface ItemDetail extends ItemBase {
  itemClass: string
  itemLevel: number
  requiredLevel: number
  updatedAt: string
  historyStep: 'hour' | 'day' // commodities are hourly, gear is daily
  variants: Variant[] // cheapest first
}
