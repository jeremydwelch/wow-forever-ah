import type { ItemDetail } from '../api/types'
import { formatCount } from '../lib/format'
import { describeBest, waysToGet, type Way } from '../lib/sources'
import { Drops, Line, Recipe, useSources } from './Sources'

// Whether to buy an item, make it or loot it. Hidden if buying it at auction is the only way.
export function HowToGet({ item }: { item: ItemDetail }) {
  const { data, error } = useSources(item)

  if (error) return <p role="alert">How to get this item didn't load. Try again in a minute.</p>
  if (!data || (data.vendorPrice === null && data.recipes.length + data.unpriced.length + data.drops.from.length === 0)) return null
  // Making it gives one without bonus stats, so that's the price to compare with.
  const ways = waysToGet(data, item.variants.find((v) => v.key === '')?.low ?? null)
  return (
    <section className="ways">
      <h2>How do I get it?</h2>
      <p className="best">{describeBest(ways)}</p>
      <ul>
        {ways.map((way) => (
          <li key={way.kind === 'craft' ? way.recipe.recipeId : way.kind}>
            <WayToGet way={way} />
          </li>
        ))}
        {data.drops.from.length > 0 && (
          <li>
            <Drops drops={data.drops} />
          </li>
        )}
      </ul>
      {data.unpriced.length > 0 && (
        <p className="note">
          {formatCount(data.unpriced.length)} {data.unpriced.length === 1 ? 'recipe is' : 'recipes are'} left out, because a reagent isn't for sale.
        </p>
      )}
    </section>
  )
}

function WayToGet({ way }: { way: Way }) {
  if (way.kind === 'craft') return <Recipe recipe={way.recipe} />
  return (
    <Line price={way.each}>
      <strong>{way.kind === 'auction' ? 'Buy it at auction' : 'Buy it from a vendor'}</strong>
      {way.kind === 'auction' && <span className="note">Lowest price now</span>}
    </Line>
  )
}

// A weapon or armor is crafted or looted. What it costs at auction is at the top of the page.
export function HowToGetGear({ item }: { item: ItemDetail }) {
  const { data, error } = useSources(item)

  if (error) return <p role="alert">How to get this item didn't load. Try again in a minute.</p>
  if (!data) return null
  const recipes = [...data.recipes, ...data.unpriced]
  return (
    <section className="ways">
      <h2>How do I get it?</h2>
      {recipes.length + data.drops.from.length === 0 && (
        <p className="note">We don't know yet. No recipe makes it, and no player has recorded looting it.</p>
      )}
      <ul>
        {recipes.map((recipe) => (
          <li key={recipe.recipeId}>
            <Recipe recipe={recipe} />
          </li>
        ))}
        {data.drops.from.length > 0 && (
          <li>
            <Drops drops={data.drops} />
          </li>
        )}
      </ul>
    </section>
  )
}
