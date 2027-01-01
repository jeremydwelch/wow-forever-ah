import type { Drop, DropKind } from '../api/types'
import { formatCount } from './format'

// Fewer loots than this say little about how often, so they're shown as counts.
const ENOUGH = 20

// Where to loot an item, such as "Great Goretusk (Redridge Mountains, skinning)".
export function describeDrop({ name, zone, how }: Drop): string {
  const details = [zone, how].filter(Boolean)
  return details.length ? `${name} (${details.join(', ')})` : name
}

// How often a loot had the item, such as "52% of 33 loots".
export function describeChance({ seen, looted }: Drop): string {
  if (looted < ENOUGH) return `${formatCount(seen)} of ${formatCount(looted)} ${looted === 1 ? 'loot' : 'loots'}`
  const percent = Math.round((100 * seen) / looted)
  return `${percent < 1 ? 'Under 1' : percent}% of ${formatCount(looted)} loots`
}

// Drops by kind, the kind with the best drop first. The order within each is kept.
export function groupDrops(drops: Drop[]): { kind: DropKind; drops: Drop[] }[] {
  const kinds = [...new Set(drops.map((drop) => drop.kind))]
  return kinds.map((kind) => ({ kind, drops: drops.filter((drop) => drop.kind === kind) }))
}
