import { Link, useLocation, useParams } from 'react-router'
import type { ItemBase, ItemDetail, Variant } from '../api/types'
import { formatMoney } from '../lib/format'
import { HowToGet, HowToGetGear } from './HowToGet'
import { ItemMarket } from './ItemMarket'
import { ItemName } from './ItemName'
import { HowToGetRecipe, WhatItMakes } from './RecipePage'
import { WhatToDo } from './WhatToDo'

// One component for each kind of item page. lib/template.ts says which item gets which.

interface Props {
  item: ItemDetail
  variant?: Variant // none if it was never listed in this house
}

// Gear can only be sold, so its prices say all there is to do with it.
export function GearItem({ item, variant }: Props) {
  return (
    <ItemMarket
      item={item}
      variant={variant}
      facts={<VendorPays price={item.vendorPays} />}
      uses={<UsedIn products={item.usedIn} />}
      sources={<HowToGetGear item={item} />}
    />
  )
}

function VendorPays({ price }: { price: number }) {
  return (
    <div>
      <dt>A vendor pays</dt>
      <dd>{price === 0 ? 'Nothing' : formatMoney(price)}</dd>
    </div>
  )
}

// A few recipes need a weapon or armor as a reagent.
function UsedIn({ products }: { products: ItemBase[] }) {
  const { houseId } = useParams()
  const { state } = useLocation() // kept, for the way back to the list
  if (products.length === 0) return null
  return (
    <p>
      Used in{' '}
      {products.map((product, i) => (
        <span key={product.id}>
          {i > 0 && ', '}
          <Link to={`/houses/${houseId}/items/${product.id}`} state={state}>
            <ItemName item={product} />
          </Link>
        </span>
      ))}
    </p>
  )
}

// A recipe can only be learned or sold, so it shows what it makes instead of what to do with it.
export function RecipeItem({ item, variant }: Props) {
  return (
    <ItemMarket
      item={item}
      variant={variant}
      facts={<VendorPays price={item.vendorPays} />}
      uses={<WhatItMakes item={item} />}
      sources={<HowToGetRecipe item={item} />}
    />
  )
}

export function MaterialItem({ item, variant }: Props) {
  return <ItemMarket item={item} variant={variant} uses={<Uses item={item} variant={variant} />} sources={<HowToGet item={item} />} />
}

function Uses({ item, variant }: Props) {
  const { houseId } = useParams()
  return (
    <>
      {variant?.key && <p className="note">What to do with it is worked out for one without bonus stats.</p>}
      <WhatToDo key={`${houseId}-${item.id}`} item={item} />
    </>
  )
}
