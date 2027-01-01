import type { ItemDetail, RecipeSource, Sources, Taught } from '../api/types'
import { formatMoney } from '../lib/format'
import { describeLearnFrom, withoutDrops } from '../lib/learn'
import { costOfOne, hasPrice } from '../lib/sources'
import { LearnFrom } from './LearnFrom'
import { describeRecipe, Drops, ItemLink, Line, Reagents, Recipe, useSources } from './Sources'

// What only a recipe's page shows: what it makes, and where to get the recipe.

export function WhatItMakes({ item }: { item: ItemDetail }) {
  const { data } = useSources(item) // HowToGetRecipe says if it didn't load
  if (!data || data.teaches.length === 0) return null
  return (
    <section className="ways">
      <h2>What does it make?</h2>
      <ul>
        {data.teaches.map((recipe) => (
          <li key={recipe.recipeId}>
            <Makes recipe={recipe} />
          </li>
        ))}
      </ul>
    </section>
  )
}

function Makes({ recipe }: { recipe: Taught }) {
  return (
    <>
      <div className="line">
        <div>
          <strong>{recipe.product ? <ItemLink item={recipe.product} /> : recipe.name}</strong>
          <span className="note">{describeRecipe({ ...recipe, learnFrom: [] })}</span>
        </div>
        {hasPrice(recipe) && <span>{formatMoney(costOfOne(recipe))} to make</span>}
      </div>
      <Reagents reagents={recipe.reagents} />
    </>
  )
}

// What the recipe costs at auction is at the top of the page.
export function HowToGetRecipe({ item }: { item: ItemDetail }) {
  const { data, error } = useSources(item)

  if (error) return <p role="alert">How to get this item didn't load. Try again in a minute.</p>
  if (!data) return null
  const places = placesToGet(data)
  const recipes = [...data.recipes, ...data.unpriced] // a few recipes can be crafted
  const soldByVendor = places.some((source) => source.kind === 'vendor')
  return (
    <section className="ways">
      <h2>How do I get it?</h2>
      {places.length + recipes.length + data.drops.from.length === 0 && data.vendorPrice === null && (
        <p className="note">We don't know yet. No player has recorded where it comes from.</p>
      )}
      <ul>
        {data.vendorPrice !== null && !soldByVendor && (
          <li>
            <Line price={data.vendorPrice}>
              <strong>Buy it from a vendor</strong>
            </Line>
          </li>
        )}
        {places.map((source, i) => (
          <li key={i}>
            <PlaceToGet source={source} price={source.kind === 'vendor' ? data.vendorPrice : null} />
          </li>
        ))}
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

function placesToGet({ teaches, drops }: Sources): RecipeSource[] {
  const sources = teaches.flatMap((recipe) => recipe.learnFrom)
  return drops.from.length > 0 ? withoutDrops(sources) : sources
}

// A trainer teaches the recipe itself, so there's no need for this item.
function PlaceToGet({ source, price }: { source: RecipeSource; price: number | null }) {
  const withoutIt = source.kind === 'trainer' || source.kind === 'profession'
  return (
    <>
      <div className="line">
        <div>
          <strong>{withoutIt ? 'Learn it without this item' : 'Get it'}</strong>
          <span className="note">{describeLearnFrom([source])}</span>
        </div>
        {price !== null && <span>{formatMoney(price)}</span>}
      </div>
      <LearnFrom sources={[source]} />
    </>
  )
}
