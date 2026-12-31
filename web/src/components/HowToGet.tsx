import { useQuery } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { Link, useLocation, useParams } from 'react-router'
import { getSources } from '../api/client'
import type { ItemDetail, Source } from '../api/types'
import { formatCount, formatEvery, formatMoney } from '../lib/format'
import { describeLearnFrom } from '../lib/learn'
import { describeSkill } from '../lib/skill'
import { describeBest, waysToGet, whereToBuy, type Way } from '../lib/sources'
import { ItemName } from './ItemName'
import { LearnFrom } from './LearnFrom'

// Whether to buy an item or make it. Hidden if buying it at auction is the only way.
export function HowToGet({ item }: { item: ItemDetail }) {
  const { houseId = '' } = useParams()
  const { data, error } = useQuery({
    queryKey: ['sources', houseId, item.id],
    queryFn: ({ signal }) => getSources(houseId, item.id, signal),
  })

  if (error) return <p role="alert">How to get this item didn't load. Try again in a minute.</p>
  if (!data || (data.vendorPrice === null && data.recipes.length + data.unpriced === 0)) return null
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
      </ul>
      {data.unpriced > 0 && (
        <p className="note">
          {formatCount(data.unpriced)} {data.unpriced === 1 ? 'recipe is' : 'recipes are'} left out, because a reagent isn't for sale.
        </p>
      )}
    </section>
  )
}

function WayToGet({ way }: { way: Way }) {
  if (way.kind === 'craft') return <Recipe recipe={way.recipe} each={way.each} />
  return (
    <Line price={way.each}>
      <strong>{way.kind === 'auction' ? 'Buy it at auction' : 'Buy it from a vendor'}</strong>
      {way.kind === 'auction' && <span className="note">Lowest price now</span>}
    </Line>
  )
}

function Line({ price, children }: { price: number; children: ReactNode }) {
  return (
    <div className="line">
      <div>{children}</div>
      <span>{formatMoney(price)}</span>
    </div>
  )
}

function Recipe({ recipe, each }: { recipe: Source; each: number }) {
  const { houseId } = useParams()
  const { state } = useLocation() // kept, for the way back to the list
  return (
    <>
      <Line price={each}>
        <strong>Make it</strong>
        <span className="note">{describeRecipe(recipe)}</span>
      </Line>
      {recipe.reagents.map((reagent) => (
        <Line key={reagent.id} price={reagent.cost}>
          {formatCount(reagent.units)} ×{' '}
          <Link to={`/houses/${houseId}/items/${reagent.id}`} state={state}>
            <ItemName item={reagent} />
          </Link>
          <span className="note">{whereToBuy(reagent)}</span>
        </Line>
      ))}
      <LearnFrom sources={recipe.learnFrom} />
    </>
  )
}

function describeRecipe({ profession, skill, learnFrom, cooldown, makes, varies }: Source): string {
  const parts = [profession]
  if (skill) parts.push(describeSkill(skill).toLowerCase())
  if (learnFrom.length) parts.push(describeLearnFrom(learnFrom))
  if (cooldown) parts.push(formatEvery(cooldown.minutes))
  if (makes > 1) parts.push(`makes ${varies ? 'about ' : ''}${formatCount(makes)}, so this is the cost of one`)
  return parts.join(', ')
}
