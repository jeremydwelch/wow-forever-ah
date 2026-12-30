import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useParams } from 'react-router'
import { getVendorDeals } from '../api/client'
import type { VendorDeal } from '../api/types'
import { ItemIcon, ItemName } from '../components/ItemIcon'
import { ItemLink } from '../components/ItemTooltip'
import { formatAge, formatCount, formatMoney } from '../lib/format'

export function VendorPage() {
  return (
    <>
      <h1>Below vendor price</h1>
      <p>Listed for at least 5 copper less than a vendor pays. Buy them, then sell them to any vendor.</p>
      <Deals />
    </>
  )
}

function Deals() {
  const { houseId = '' } = useParams()
  const [now] = useState(Date.now) // when the page opened
  const { data, error, isPending } = useQuery({
    queryKey: ['vendor-deals', houseId],
    queryFn: ({ signal }) => getVendorDeals(houseId, signal),
  })

  if (isPending) return <p className="note">Loading…</p>
  if (error) return <p role="alert">The deals didn't load. Try again in a minute.</p>
  if (!data?.updatedAt) return <p>Nothing here is listed below vendor price right now.</p>
  return (
    <>
      <p className="note">Prices from {formatAge(Date.parse(data.updatedAt), now)}, so some may be gone. Most profit first.</p>
      <ul className="results deals">
        {data.deals.map((deal) => (
          <Deal key={`${deal.id} ${deal.variant}`} houseId={houseId} deal={deal} />
        ))}
      </ul>
    </>
  )
}

function Deal({ houseId, deal }: { houseId: string; deal: VendorDeal }) {
  const query = deal.variant && `?${new URLSearchParams({ variant: deal.variant })}`
  return (
    <li>
      <ItemLink item={deal} to={`/houses/${houseId}/items/${deal.id}${query}`} state={{ from: 'vendor' }}>
        <ItemIcon item={deal} />
        <span className="name">
          <ItemName item={deal} />
          <span className="note">
            {formatCount(deal.units)} from {formatMoney(deal.low)} each, vendor pays {formatMoney(deal.vendorPrice)}
          </span>
        </span>
        <span className="price">
          {formatMoney(deal.profit)} profit
          <span className="note">Costs {formatMoney(deal.cost)}</span>
        </span>
      </ItemLink>
    </li>
  )
}
