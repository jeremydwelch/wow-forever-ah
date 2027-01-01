import type { CraftBuy, Source, Sources } from '../api/types'
import { formatCount, formatMoney } from './format'

// One way to get an item. each is the cost of one, in copper.
export type Way = { kind: 'auction' | 'vendor'; each: number } | { kind: 'craft'; each: number; recipe: Source }

const HEADLINES = { auction: 'Buy it at auction', vendor: 'Buy it from a vendor', craft: 'Make it' }

// Every way with a known price, cheapest first. low is the lowest price at auction.
export function waysToGet({ vendorPrice, recipes }: Sources, low: number | null): Way[] {
  const ways: Way[] = recipes.map((recipe) => ({ kind: 'craft', each: costOfOne(recipe), recipe }))
  if (low !== null) ways.push({ kind: 'auction', each: low })
  if (vendorPrice !== null) ways.push({ kind: 'vendor', each: vendorPrice })
  return ways.sort((a, b) => a.each - b.each)
}

export function costOfOne({ cost, makes }: Source): number {
  return Math.ceil(cost / makes)
}

// Whether everything a recipe takes can be bought now.
export function hasPrice({ reagents }: Source): boolean {
  return reagents.length > 0 && reagents.every((reagent) => !reagent.soldOut)
}

// What to do, and how much less it costs than the best way of another kind.
export function describeBest(ways: Way[]): string {
  const best = ways[0]
  if (!best) return "It can't be bought or made right now"
  const other = ways.find((way) => way.kind !== best.kind)
  const saved = other ? other.each - best.each : 0
  return HEADLINES[best.kind] + (saved > 0 ? `, and save ${formatMoney(saved)}` : '')
}

export function whereToBuy({ units, vendorUnits }: CraftBuy): string {
  if (vendorUnits === 0) return 'At auction'
  if (vendorUnits === units) return 'From a vendor'
  return `${formatCount(units - vendorUnits)} at auction, ${formatCount(vendorUnits)} from a vendor`
}
