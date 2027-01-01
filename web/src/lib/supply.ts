import type { Sales } from '../api/types'
import { formatCount } from './format'

// How many sell in a day. The high end counts units that left and may have sold.
export function describeSoldPerDay({ days, sold, unknown }: Sales): string {
  return describeRange(sold / days, (sold + unknown) / days)
}

// How long what's for sale would last if no more were listed. Null if maybe none
// sell, as there's no upper end then, or if none are for sale.
export function describeSupply(units: number, { days, sold, unknown }: Sales): string | null {
  if (units === 0 || sold === 0) return null
  const longest = (units * days) / sold
  if (longest < 1) return 'Under 1 day'
  const text = describeRange((units * days) / (sold + unknown), longest)
  return `${text} ${text === '1' ? 'day' : 'days'}`
}

function describeRange(low: number, high: number): string {
  const [from, to] = [formatRate(low), formatRate(high)]
  return from === to ? from : `${from} to ${to}`
}

// Tenths only matter for small numbers.
export function formatRate(n: number): string {
  return formatCount(n < 10 ? Math.round(n * 10) / 10 : Math.round(n))
}
