import type { HistoryPoint } from '../api/types'
import { formatMoney } from '../lib/format'
import { weekdayPrices, type WeekdayPrice } from '../lib/series'

const NAMES = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday']

// Bars show the difference from a usual day, because bars of the full price
// would all look the same length.
export function WeekdayChart({ history }: { history: HistoryPoint[] }) {
  const prices = weekdayPrices(history)
  if (prices.length < 2) return null // nothing to compare

  const usual = prices.reduce((sum, p) => sum + p.average, 0) / prices.length
  const widest = Math.max(...prices.map((p) => Math.abs(p.average - usual)))
  return (
    <section className="weekdays">
      <h2>Average price by day of the week</h2>
      <p className="note">
        The average lowest price, compared with the whole week ({formatMoney(Math.round(usual))}). {basis(prices)}
      </p>
      <table>
        <tbody>
          {prices.map((p) => (
            <Row key={p.weekday} price={p} difference={p.average - usual} usual={usual} widest={widest} />
          ))}
        </tbody>
      </table>
    </section>
  )
}

// One Monday says little about Mondays, so say how many there were.
function basis(prices: WeekdayPrice[]): string {
  const fewest = Math.min(...prices.map((p) => p.days))
  return fewest < 3 ? 'Some days have only one or two weeks of data, so this may be chance.' : `Based on at least ${fewest} of each day.`
}

interface RowProps {
  price: WeekdayPrice
  difference: number
  usual: number
  widest: number
}

function Row({ price, difference, usual, widest }: RowProps) {
  const name = NAMES[price.weekday]!
  const percent = Math.round((difference / usual) * 100)
  const width = widest === 0 ? 0 : (Math.abs(difference) / widest) * 50
  return (
    <tr>
      <th scope="row">
        {name.slice(0, 3)}
        <span className="long">{name.slice(3)}</span>
      </th>
      <td className="money">{formatMoney(Math.round(price.average))}</td>
      <td>
        <div className="versus">
          <span className={`fill ${difference < 0 ? 'below' : 'above'}`} style={{ width: `${width}%` }} />
        </div>
      </td>
      <td>{percent > 0 ? `+${percent}%` : `${percent}%`}</td>
    </tr>
  )
}
