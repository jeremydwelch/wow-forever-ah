import { useQuery } from '@tanstack/react-query'
import { Link, useLocation, useParams, useSearchParams } from 'react-router'
import { getItem } from '../api/client'
import type { ItemDetail, Variant } from '../api/types'
import { ItemIcon } from '../components/ItemIcon'
import { ItemName } from '../components/ItemName'
import { GearItem, MaterialItem, RecipeItem } from '../components/ItemTemplates'
import { formatPrice } from '../lib/format'
import { templateOf } from '../lib/template'

const TEMPLATES = { gear: GearItem, recipe: RecipeItem, material: MaterialItem }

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
  const Template = TEMPLATES[templateOf(item.itemClass)]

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
      {variant ? <Template item={item} variant={variant} /> : <p>None listed, and no history yet.</p>}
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
