import type { Inside, InsideItem } from '../api/types'
import { formatCount, formatShare } from './format'

// Fewer opened than this say little about what one is worth.
const ENOUGH = 20

// What opening one earns, or why that can't be said.
export function describeInside({ opened, each }: Inside): string {
  if (opened < ENOUGH) return `Only ${formatCount(opened)} ${opened === 1 ? 'was' : 'were'} opened: too few to say what one is worth`
  return `Open it: about ${formatShare(each)} each`
}

// How much of an item there is, and what it sells for.
export function describeFound({ seen, units, each, vendor, asking }: InsideItem, opened: number): string {
  const found = `${formatCount(units)} in an average one (in ${formatCount(seen)} of ${formatCount(opened)})`
  if (each === null) return `${found}. No price`
  const where = vendor ? 'to a vendor' : asking ? 'asked at auction, none sold' : 'at auction'
  return `${found}. ${formatShare(each)} each ${where}`
}
