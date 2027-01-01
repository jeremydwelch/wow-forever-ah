import { useQuery } from '@tanstack/react-query'
import { useMemo, useState } from 'react'
import { Link, useLocation, useParams, useSearchParams } from 'react-router'
import { getItem } from '../api/client'
import type { ItemDetail, LadderStep, Sales, Variant, Worth } from '../api/types'
import { ButtonGroup } from '../components/ButtonGroup'
import { Depth } from '../components/Depth'
import { HistoryChart } from '../components/HistoryChart'
import { HowToGet } from '../components/HowToGet'
import { ItemIcon } from '../components/ItemIcon'
import { ItemDetails, ItemName } from '../components/ItemName'
import { WeekdayChart } from '../components/WeekdayChart'
import { WhatToDo } from '../components/WhatToDo'
import { FEW_SALES, formatAge, formatCount, formatMoney, formatPoint, formatPrice } from '../lib/format'
import { toPoints, type Point } from '../lib/series'
import { describeSoldPerDay, describeSupply, formatRate } from '../lib/supply'

export default function ItemPage() {
  return (
    <>
      <BackToSearch />
      <ItemLoader />
    </>
  )
}

// Goes back to the list you came from, or to an empty search.
function BackToSearch() {
  const { houseId } = useParams()
  const { state } = useLocation()
  if (state?.from === 'flips') {
    return (
      <Link className="back" to={`/houses/${houseId}/flips`}>
        ← Back to flips
      </Link>
    )
  }
  if (state?.from === 'vendor') {
    return (
      <Link className="back" to={`/houses/${houseId}/vendor`}>
        ← Back to vendor deals
      </Link>
    )
  }
  if (state?.from === 'crafting') {
    return (
      <Link className="back" to={`/houses/${houseId}/crafting?${state.query}`}>
        ← Back to crafting
      </Link>
    )
  }
  const text: string = state?.search ?? ''
  const query = text && `?${new URLSearchParams({ search: text })}`
  return (
    <Link className="back" to={`/houses/${houseId}${query}`}>
      ← Back to search
    </Link>
  )
}

function ItemLoader() {
  const { houseId = '', itemId = '' } = useParams()
  const { data: item, error, isPending } = useQuery({
    queryKey: ['item', houseId, itemId],
    queryFn: ({ signal }) => getItem(houseId, itemId, signal),
  })

  if (isPending) return <p className="note">Loading…</p>
  if (error) return <p role="alert">This item didn't load. Try again in a minute.</p>
  if (!item) {
    return (
      <p>
        We haven't seen this item in this auction house. <Link to={`/houses/${houseId}`}>Search for another</Link>
      </p>
    )
  }
  return <Item item={item} />
}

function Item({ item }: { item: ItemDetail }) {
  const [params, setParams] = useSearchParams()
  const { state } = useLocation() // kept, for the way back to search
  const variant = item.variants.find((v) => v.key === params.get('variant')) ?? item.variants[0]

  function pickVariant(key: string) {
    const next = new URLSearchParams(params) // keeps the reagents ticked in WhatToDo
    next.set('variant', key)
    setParams(next, { replace: true, state })
  }

  return (
    <>
      <div className="title">
        <ItemIcon item={item} />
        <div>
          <h1>
            <ItemName item={item} />
          </h1>
          <p className="note">{describe(item)}</p>
        </div>
      </div>
      {item.variants.length > 1 && variant && (
        <VariantPicker variants={item.variants} chosen={variant.key} pick={pickVariant} />
      )}
      {variant ? <VariantView item={item} variant={variant} /> : <p>None listed, and no history yet.</p>}
    </>
  )
}

function describe(item: ItemDetail): string {
  const parts = [item.itemClass, `item level ${item.itemLevel}`]
  if (item.requiredLevel > 0) parts.push(`requires level ${item.requiredLevel}`)
  return parts.join(', ')
}

interface PickerProps {
  variants: Variant[]
  chosen: string
  pick: (key: string) => void
}

// The API gives bonus numbers, not names such as "of the Bear".
function VariantPicker({ variants, chosen, pick }: PickerProps) {
  return (
    <label className="variant">
      Bonus stats
      <select value={chosen} onChange={(e) => pick(e.target.value)}>
        {variants.map((v) => (
          <option key={v.key} value={v.key}>
            {v.key ? `Bonus ${v.key}` : 'None'}: {formatPrice(v.low)}
          </option>
        ))}
      </select>
    </label>
  )
}

function VariantView({ item, variant }: { item: ItemDetail; variant: Variant }) {
  const { houseId } = useParams()
  return (
    <>
      <NowPrices item={item} variant={variant} />
      <div className="columns">
        <div>
          {variant.key && <p className="note">What to do with it is worked out for one without bonus stats.</p>}
          <WhatToDo key={`${houseId}-${item.id}`} item={item} />
          <History step={item.historyStep} variant={variant} />
          <WeekdayChart history={variant.history} />
        </div>
        <div>
          <HowToGet item={item} />
          <ItemDetails item={item} />
          <Ladder steps={variant.ladder} total={variant.units} />
          {variant.low !== null && (
            <Depth key={`${houseId}-${item.id}-${variant.key}`} steps={variant.ladder} price={variant.worth?.price ?? variant.low} />
          )}
        </div>
      </div>
    </>
  )
}

function NowPrices({ item, variant }: { item: ItemDetail; variant: Variant }) {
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
