import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, useParams } from 'react-router'
import { getFlips } from '../api/client'
import type { Flip } from '../api/types'
import { ItemIcon } from '../components/ItemIcon'
import { ItemName } from '../components/ItemName'
import { formatAge, formatCount, formatMoney } from '../lib/format'

export function FlipsPage() {
  return (
    <>
      <h1>Flips</h1>
      <p>Buy these at auction and sell them there again, for a profit of 10 silver or more.</p>
      <details>
        <summary>How is this worked out?</summary>
        <ul>
          <li>You buy every unit cheaper than the price you sell for, because any left would sell before yours.</li>
          <li>You sell for what it's worth, or for the lowest price left if that's less.</li>
          <li>Only what one seller can expect to sell in a day is listed. Sales are guesses, so this can be wrong.</li>
          <li>The auction house's cut is taken off, and the deposits you can expect to lose when a listing doesn't sell.</li>
          <li>If a price has just dropped for good, an item can look like a flip when it isn't. Check its graph before you buy.</li>
        </ul>
      </details>
      <List />
    </>
  )
}

function List() {
  const { houseId = '' } = useParams()
  const [now] = useState(Date.now) // when the page opened
  const { data, error, isPending } = useQuery({
    queryKey: ['flips', houseId],
    queryFn: ({ signal }) => getFlips(houseId, signal),
  })

  if (isPending) return <p className="note">Loading…</p>
  if (error) return <p role="alert">The flips didn't load. Try again in a minute.</p>
  if (!data?.updatedAt) return <p>We found no flips here right now.</p>
  return (
    <>
      <p className="note">Prices from {formatAge(Date.parse(data.updatedAt), now)}, so some may be gone. Most profit first.</p>
      <ul className="results deals">
        {data.flips.map((flip) => (
          <Row key={`${flip.id} ${flip.variant}`} houseId={houseId} flip={flip} />
        ))}
      </ul>
    </>
  )
}

function Row({ houseId, flip }: { houseId: string; flip: Flip }) {
  const query = flip.variant && `?${new URLSearchParams({ variant: flip.variant })}`
  const prices = flip.low === flip.dearest ? formatMoney(flip.low) : `${formatMoney(flip.low)} to ${formatMoney(flip.dearest)}`
  return (
    <li>
      <Link to={`/houses/${houseId}/items/${flip.id}${query}`} state={{ from: 'flips' }}>
        <ItemIcon item={flip} />
        <span className="name">
          <ItemName item={flip} />
          <span className="note">
            Buy {formatCount(flip.units)} at {prices} each, sell at {formatMoney(flip.salePrice)}
          </span>
        </span>
        <span className="price">
          {formatMoney(flip.profit)} profit
          <span className="note">Costs {formatMoney(flip.cost)}</span>
        </span>
      </Link>
    </li>
  )
}
