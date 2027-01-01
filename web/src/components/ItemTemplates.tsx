import { useParams } from 'react-router'
import type { ItemDetail, Variant } from '../api/types'
import { HowToGet } from './HowToGet'
import { ItemMarket } from './ItemMarket'
import { WhatToDo } from './WhatToDo'

// One component for each kind of item page. lib/template.ts says which item gets which.

interface Props {
  item: ItemDetail
  variant: Variant
}

export function GearItem({ item, variant }: Props) {
  return <ItemMarket item={item} variant={variant} uses={<Uses item={item} variant={variant} />} sources={<HowToGet item={item} />} />
}

export function RecipeItem({ item, variant }: Props) {
  return <ItemMarket item={item} variant={variant} uses={<Uses item={item} variant={variant} />} sources={<HowToGet item={item} />} />
}

export function MaterialItem({ item, variant }: Props) {
  return <ItemMarket item={item} variant={variant} uses={<Uses item={item} variant={variant} />} sources={<HowToGet item={item} />} />
}

function Uses({ item, variant }: Props) {
  const { houseId } = useParams()
  return (
    <>
      {variant.key && <p className="note">What to do with it is worked out for one without bonus stats.</p>}
      <WhatToDo key={`${houseId}-${item.id}`} item={item} />
    </>
  )
}
