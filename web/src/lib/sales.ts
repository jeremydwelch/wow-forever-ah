import type { Demand } from '../api/types'
import { formatCount } from './format'

// How many units one seller can expect to sell in a day.
export function describeDemand({ asking, sells, confidence, soldDays, salesDays }: Demand): string {
  if (asking) return 'No recent sales, so this uses the asking price'
  if (sells === null) return 'Too few days of sales to say how many sell'
  if (sells === 0) return `Sold for this much on ${soldDays} of the last ${salesDays} days`
  return `Sells ${formatCount(sells)} a day, ${confidence} confidence`
}
