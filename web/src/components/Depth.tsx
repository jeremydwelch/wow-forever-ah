import { useState, type ReactNode } from 'react'
import type { LadderStep } from '../api/types'
import { buy, countUnits, hasMore, unitsAhead } from '../lib/depth'
import { formatCount, formatMoney, formatShare, parseMoney } from '../lib/format'

// The lowest price is only true for the first few units. This works out the rest.
export function Depth({ steps, price }: { steps: LadderStep[]; price: number }) {
  return (
    <section className="depth">
      <h2>Buying or selling several</h2>
      <Buying steps={steps} />
      <Selling steps={steps} price={price} />
    </section>
  )
}

function Buying({ steps }: { steps: LadderStep[] }) {
  const [text, setText] = useState('10')
  const units = Number(text)
  const valid = Number.isSafeInteger(units) && units > 0
  return (
    <>
      <label>
        Units to buy
        <input type="number" min={1} step={1} inputMode="numeric" value={text} onChange={(e) => setText(e.target.value)} />
      </label>
      {valid ? <Cost steps={steps} units={units} /> : text && <p className="note">Enter a whole number.</p>}
    </>
  )
}

function Cost({ steps, units }: { steps: LadderStep[]; units: number }) {
  const purchase = buy(steps, units)
  if (!purchase) {
    const known = formatCount(countUnits(steps))
    return <p className="note">{hasMore(steps) ? `We only know the prices of the cheapest ${known}.` : `Only ${known} can be bought now.`}</p>
  }
  const none = hasMore(steps) ? 'Not known' : 'None left'
  return (
    <Facts>
      <Fact label="Cost" value={formatMoney(purchase.cost)} />
      <Fact label="Average for one" value={formatShare(purchase.cost / units)} />
      <Fact label="Lowest price left" value={purchase.next === null ? none : formatMoney(purchase.next)} />
    </Facts>
  )
}

function Selling({ steps, price }: { steps: LadderStep[]; price: number }) {
  const [text, setText] = useState(formatMoney(price))
  const copper = parseMoney(text)
  return (
    <>
      <label>
        Your price for one
        <input value={text} autoComplete="off" onChange={(e) => setText(e.target.value)} />
      </label>
      {copper ? <Ahead steps={steps} price={copper} /> : text && <p className="note">Write a price like 1g 20s 5c.</p>}
    </>
  )
}

function Ahead({ steps, price }: { steps: LadderStep[]; price: number }) {
  const { cheaper, same, more } = unitsAhead(steps, price)
  return (
    <Facts>
      <Fact label="Units for sale for less" value={(more ? 'At least ' : '') + formatCount(cheaper)} />
      <Fact label="Units at the same price" value={more ? 'Not known' : formatCount(same)} />
    </Facts>
  )
}

function Facts({ children }: { children: ReactNode }) {
  return (
    <table aria-live="polite">
      <tbody>{children}</tbody>
    </table>
  )
}

function Fact({ label, value }: { label: string; value: string }) {
  return (
    <tr>
      <th scope="row">{label}</th>
      <td>{value}</td>
    </tr>
  )
}
