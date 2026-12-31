import { FEW_SALES, formatCount } from './format'

const SALES_DAYS = 14

// How often something sells. sold is units over 14 finished days, null if not worked out.
export function describeSales({ asking, sold, slow }: { asking: boolean; sold: number | null; slow: boolean }): string {
  if (sold === null) return 'Sales not known yet'
  if (asking || sold === 0) return 'No recent sales, so this uses the asking price'
  if (sold < FEW_SALES) return `Rough guess: only ${formatCount(sold)} sold in ${SALES_DAYS} days`
  const often = sold < SALES_DAYS ? `${formatCount(sold)} sold in ${SALES_DAYS} days` : `About ${formatCount(Math.round(sold / SALES_DAYS))} sold a day`
  return slow ? `${often}, a slow seller` : often
}
