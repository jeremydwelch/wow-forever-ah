// What the API returns. The same shapes are in internal/store/site.go. Prices are copper per unit. A price is null when
// nothing for sale has a buyout.

export interface House {
  id: number
  faction: string | null
  rulesetId: number | null // null unless in app.house_rulesets; the picker uses lib/house.ts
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

// What it sold for over the last 14 finished days. Sales are guesses from listings that went away.
export interface Worth {
  price: number | null // the middle price of the units sold; null = nothing sold
  sold: number // units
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
  worth: Worth | null // null = not worked out yet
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
