// What the API returns. The same shapes are in internal/store/site.go. Prices are copper per unit. A price is null when
// nothing for sale has a buyout.

export interface House {
  id: number
  faction: string | null
  rulesetId: number | null // null until someone confirms it in game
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
  trend: (number | null)[] // lowest price each finished day, oldest first; null = none listed or no data
}

export interface LadderStep {
  price: number
  units: number
}

export interface HistoryPoint {
  at: string // a time for hourly history, YYYY-MM-DD for daily
  low: number | null
  units: number // 0 = none listed
}

export interface Variant {
  key: string // '' for an item without bonus stats
  low: number | null // now
  median: number | null
  units: number
  listings: number
  ladder: LadderStep[] // cheapest first
  history: HistoryPoint[] // oldest first; hours or days without data are left out
}

export interface ItemDetail extends ItemBase {
  itemClass: string
  itemLevel: number
  requiredLevel: number
  updatedAt: string
  historyStep: 'hour' | 'day' // commodities are hourly, gear is daily
  variants: Variant[] // cheapest first
}
