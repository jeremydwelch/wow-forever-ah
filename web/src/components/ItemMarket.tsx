import { useMemo, useState, type ReactNode } from 'react'
import { useParams } from 'react-router'
import type { ItemDetail, LadderStep, Sales, Variant, Worth } from '../api/types'
import { FEW_SALES, formatAge, formatCount, formatMoney, formatPoint, formatPrice } from '../lib/format'
import { toPoints, type Point } from '../lib/series'
import { describeSoldPerDay, describeSupply, formatRate } from '../lib/supply'
import { ButtonGroup } from './ButtonGroup'
import { Depth } from './Depth'
import { HistoryChart } from './HistoryChart'
import { ItemDetails } from './ItemName'
import { WeekdayChart } from './WeekdayChart'

interface MarketProps {
  item: ItemDetail
  variant?: Variant // none if it was never listed in this house
  facts?: ReactNode // after the auction prices
  uses: ReactNode // first in the left column
  sources: ReactNode // first in the right column
}

// The prices, history and details every item page has, around what its template adds.
export function ItemMarket({ item, variant, facts, uses, sources }: MarketProps) {
  const { houseId } = useParams()
  return (
    <>
      {variant ? <NowPrices item={item} variant={variant} facts={facts} /> : <NeverListed facts={facts} />}
      <div className="columns">
        <div>
          {uses}
          {variant && <History step={item.historyStep} variant={variant} />}
          {variant && <WeekdayChart history={variant.history} />}
        </div>
        <div>
          {sources}
          <ItemDetails item={item} />
          {variant && <Ladder steps={variant.ladder} total={variant.units} />}
          {variant && variant.low !== null && (
            <Depth key={`${houseId}-${item.id}-${variant.key}`} steps={variant.ladder} price={variant.worth?.price ?? variant.low} />
          )}
        </div>
      </div>
    </>
  )
}

function NeverListed({ facts }: Pick<MarketProps, 'facts'>) {
  return (
    <>
      <p>None listed, and no history yet.</p>
      {facts && <dl className="now">{facts}</dl>}
    </>
  )
}

function NowPrices({ item, variant, facts }: Pick<MarketProps, 'item' | 'facts'> & { variant: Variant }) {
  const [now] = useState(Date.now) // when the page opened
  return (
    <dl className="now">
      <WorthFact worth={variant.worth} />
      <div className="lead">
        <dt>Lowest price</dt>
        <dd>{variant.units === 0 ? 'None listed' : formatPrice(variant.low)}</dd>
      </div>
      <div>
        <dt>Median asking price</dt>
        <dd>{variant.median === null ? '–' : formatMoney(variant.median)}</dd>
      </div>
      {facts}
      <div>
        <dt>For sale</dt>
        <dd>
          {formatCount(variant.units)} in {formatCount(variant.listings)} {variant.listings === 1 ? 'listing' : 'listings'}
        </dd>
      </div>
      {variant.sales && <SalesFacts sales={variant.sales} units={variant.units} />}
      <div>
        <dt>Updated</dt>
        <dd>{formatAge(Date.parse(item.updatedAt), now)}</dd>
      </div>
    </dl>
  )
}

function WorthFact({ worth }: { worth: Worth | null }) {
  if (!worth || worth.price === null) {
    return (
      <div>
        <dt>Worth</dt>
        <dd>{worth ? 'No recent sales' : 'Not known yet'}</dd>
      </div>
    )
  }
  return (
    <div className="lead">
      <dt>Worth</dt>
      <dd>{formatMoney(worth.price)}</dd>
      <dd className="note">
        {worth.sold < FEW_SALES ? 'Rough guess: only ' : 'From about '}
        {formatCount(worth.sold)} sold in 14 days
      </dd>
    </div>
  )
}

function SalesFacts({ sales, units }: { sales: Sales; units: number }) {
  const supply = describeSupply(units, sales)
  return (
    <>
      <div>
        <dt>Sold a day</dt>
        <dd>{describeSoldPerDay(sales)}</dd>
        <dd className="note">Guessed over {sales.days} {sales.days === 1 ? 'day' : 'days'}</dd>
      </div>
      {supply && (
        <div>
          <dt>Days of supply</dt>
          <dd>{supply}</dd>
          <dd className="note">About {formatRate(sales.added / sales.days)} newly listed a day</dd>
        </div>
      )}
    </>
  )
}

const RANGES = [
  { value: 1, label: '24 hours' },
  { value: 7, label: '7 days' },
  { value: 30, label: '30 days' },
]

function History({ step, variant }: { step: 'hour' | 'day'; variant: Variant }) {
  const [days, setDays] = useState(7)
  const points = useMemo(() => toPoints(variant.history, step, days), [variant, step, days])
  const ranges = step === 'hour' ? RANGES : RANGES.filter((r) => r.value > 1) // one point is no graph

  return (
    <section>
      <div className="heading">
        <h2>Lowest price and units for sale</h2>
        <ButtonGroup label="Time range" options={ranges} value={days} onPick={setDays} />
      </div>
      {points.length === 0 ? <p className="note">No history yet.</p> : <HistoryChart points={points} step={step} />}
      {points.length > 0 && <HistoryTable points={points} step={step} />}
    </section>
  )
}

// The chart's numbers for screen readers, and anyone who prefers a table.
function HistoryTable({ points, step }: { points: Point[]; step: 'hour' | 'day' }) {
  const [open, setOpen] = useState(false)
  return (
    <details onToggle={(e) => setOpen(e.currentTarget.open)}>
      <summary>Show as a table</summary>
      {open && (
        <div className="scroll">
          <table>
            <thead>
              <tr>
                <th>{step === 'hour' ? 'Time' : 'Day'}</th>
                <th>Lowest price</th>
                <th>For sale</th>
              </tr>
            </thead>
            <tbody>
              {points.toReversed().map((p) => (
                <tr key={p.time}>
                  <td>{formatPoint(p.time, step)}</td>
                  <td>{p.units === null ? 'No data' : formatPrice(p.low)}</td>
                  <td>{p.units === null ? '' : formatCount(p.units)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </details>
  )
}

const LADDER_ROWS = 12

function Ladder({ steps: all, total }: { steps: LadderStep[]; total: number }) {
  const steps = all.slice(0, LADDER_ROWS)
  const most = Math.max(...steps.map((s) => s.units))
  const shown = steps.reduce((sum, s) => sum + s.units, 0)
  return (
    <section>
      <div className="heading">
        <h2>For sale at each price</h2>
      </div>
      {steps.length === 0 && <p className="note">Nothing has a buyout right now.</p>}
      <table className="ladder">
        <tbody>
          {steps.map((s) => (
            <tr key={s.price}>
              <th scope="row">{formatMoney(s.price)}</th>
              <td className="amount">
                <span className="fill" style={{ width: `${(s.units / most) * 100}%` }} />
              </td>
              <td>{formatCount(s.units)}</td>
            </tr>
          ))}
        </tbody>
      </table>
      {shown < total && <p className="note">{formatCount(total - shown)} more cost more, or have no buyout.</p>}
    </section>
  )
}
