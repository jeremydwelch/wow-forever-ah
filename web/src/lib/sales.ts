import { FEW_SALES, formatCount } from './format'

const SALES_DAYS = 14

// How often something sells. sold is units over 14 finished days, null if not worked out.
export function describeSales({ asking, sold }: { asking: boolean; sold: number | null }): string {
  if (sold === null) return 'Sales not known yet'
  if (asking || sold === 0) return 'No recent sales, so this uses the asking price'
  if (sold < FEW_SALES) return `Rough guess: only ${formatCount(sold)} sold in ${SALES_DAYS} days`
  if (sold < SALES_DAYS) return `${formatCount(sold)} sold in ${SALES_DAYS} days`
  return `About ${formatCount(Math.round(sold / SALES_DAYS))} sold a day`
}
