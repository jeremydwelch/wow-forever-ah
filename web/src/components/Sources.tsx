import { useQuery } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { Link, useLocation, useParams } from 'react-router'
import { getSources } from '../api/client'
import type { CraftBuy, Drop, DropKind, ItemBase, RecipeItem, Source, Sources } from '../api/types'
import { describeChance, describeDrop, groupDrops } from '../lib/drops'
import { formatCount, formatEvery, formatMoney } from '../lib/format'
import { describeLearnFrom, withoutDrops } from '../lib/learn'
import { describeSkill } from '../lib/skill'
import { costOfOne, hasPrice, whereToBuy } from '../lib/sources'
import { ItemName } from './ItemName'
import { LearnFrom } from './LearnFrom'

// What the "How do I get it?" sections share.

export function useSources(item: ItemBase) {
  const { houseId = '' } = useParams()
  return useQuery({
    queryKey: ['sources', houseId, item.id],
    queryFn: ({ signal }) => getSources(houseId, item.id, signal),
  })
}

// price is null for what isn't for sale.
export function Line({ price, children }: { price: number | null; children: ReactNode }) {
  return (
    <div className="line">
      <div>{children}</div>
      <span>{price === null ? 'Not for sale' : formatMoney(price)}</span>
    </div>
  )
}

// What a recipe takes, what it costs, and how to learn it.
export function Recipe({ recipe }: { recipe: Source }) {
  const known = recipe.taughtBy.some((item) => item.drops.from.length > 0)
  return (
    <>
      <div className="line">
        <div>
          <strong>Make it</strong>
          <span className="note">{describeRecipe(recipe)}</span>
        </div>
        {hasPrice(recipe) && <span>{formatMoney(costOfOne(recipe))}</span>}
      </div>
      <Reagents reagents={recipe.reagents} />
      {recipe.taughtBy.map((item) => (
        <TaughtBy key={item.id} item={item} />
      ))}
      <LearnFrom sources={known ? withoutDrops(recipe.learnFrom) : recipe.learnFrom} />
    </>
  )
}

export function Reagents({ reagents }: { reagents: CraftBuy[] }) {
  return reagents.map((reagent) => (
    <Line key={reagent.id} price={reagent.soldOut ? null : reagent.cost}>
      {formatCount(reagent.units)} × <ItemLink item={reagent} />
      {!reagent.soldOut && <span className="note">{whereToBuy(reagent)}</span>}
    </Line>
  ))
}

// The item that teaches a recipe, and what drops that item.
function TaughtBy({ item }: { item: RecipeItem }) {
  return (
    <>
      <div className="line">
        <div>
          Learn it from <ItemLink item={item} />
          {item.drops.from.length > 0 && <span className="note">Drops from:</span>}
        </div>
      </div>
      <DropList drops={item.drops} />
    </>
  )
}

export function ItemLink({ item }: { item: ItemBase }) {
  const { houseId } = useParams()
  const { state } = useLocation() // kept, for the way back to the list
  return (
    <Link to={`/houses/${houseId}/items/${item.id}`} state={state}>
      <ItemName item={item} />
    </Link>
  )
}

// Where players recorded looting it. Ordered by rate and by how sure it is, so a higher rate from few loots can come later.
export function Drops({ drops }: { drops: Sources['drops'] }) {
  return (
    <>
      <DropHeading title="Loot it" explain />
      <DropList drops={drops} />
    </>
  )
}

const KIND_TITLES: Record<DropKind, string> = { gather: 'Gather it', mob: 'Kill mobs', other: 'Open or find it' }

// The same with a list for each way to farm it, as items of a list.
export function DropsByKind({ drops }: { drops: Sources['drops'] }) {
  const groups = groupDrops(drops.from)
  return groups.map((group, i) => (
    <li key={group.kind}>
      <DropHeading title={KIND_TITLES[group.kind]} explain={i === 0} />
      <DropLines drops={group.drops} />
      {i === groups.length - 1 && <MoreDrops more={drops.more} />}
    </li>
  ))
}

function DropHeading({ title, explain }: { title: string; explain: boolean }) {
  return (
    <div className="line">
      <div>
        <strong>{title}</strong>
        {explain && (
          <span className="note">How often each had it, as players recorded. The best first, where more loots count as surer</span>
        )}
      </div>
    </div>
  )
}

function DropList({ drops }: { drops: Sources['drops'] }) {
  return (
    <>
      <DropLines drops={drops.from} />
      <MoreDrops more={drops.more} />
    </>
  )
}

function DropLines({ drops }: { drops: Drop[] }) {
  return drops.map((drop) => (
    <div key={describeDrop(drop)} className="line">
      <div>{describeDrop(drop)}</div>
      <span>{describeChance(drop)}</span>
    </div>
  ))
}

function MoreDrops({ more }: { more: number }) {
  if (more === 0) return null
  return <p className="note">{formatCount(more)} more {more === 1 ? 'place is' : 'places are'} left out.</p>
}

export function describeRecipe({ profession, skill, learnFrom, cooldown, makes, varies }: Source): string {
  const parts = [profession]
  if (skill) parts.push(describeSkill(skill).toLowerCase())
  if (learnFrom.length) parts.push(describeLearnFrom(learnFrom))
  if (cooldown) parts.push(formatEvery(cooldown.minutes))
  if (makes > 1) parts.push(`makes ${varies ? 'about ' : ''}${formatCount(makes)}, so this is the cost of one`)
  return parts.join(', ')
}
