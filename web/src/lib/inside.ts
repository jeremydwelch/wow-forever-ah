import type { Inside, InsideItem } from '../api/types'
import { formatCount, formatShare } from './format'

// Fewer opened than this say little about what one is worth.
const ENOUGH = 20

// Whether enough were opened to say what one is worth.
export function knowsWorth({ opened }: Inside): boolean {
  return opened >= ENOUGH
}

// What opening one earns, or why that can't be said.
export function describeInside(inside: Inside): string {
  const opened = `${formatCount(inside.opened)} that players opened`
  if (!knowsWorth(inside)) return `Or open it. We only know of ${opened}: too few to say what one is worth.`
  return `Or open it: what's inside sells for about ${formatShare(inside.each)}, going by ${opened}. Each amount is what the item adds to that.`
}

// How often an item is inside and what it sells for, such as "In 26 of 309. 9s 50c each, asked at auction".
export function describeFound({ seen, units, each, vendor, asking }: InsideItem, opened: number): string {
  const many = units > seen ? `, about ${formatCount(Math.round((units / seen) * 10) / 10)} at a time` : ''
  const found = `In ${formatCount(seen)} of ${formatCount(opened)}${many}`
  if (each === null) return `${found}. No price`
  const where = vendor ? 'to a vendor' : asking ? 'asked at auction' : 'at auction'
  return `${found}. ${formatShare(each)} each, ${where}`
}
