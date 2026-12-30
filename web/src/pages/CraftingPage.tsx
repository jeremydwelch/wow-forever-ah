import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useParams, useSearchParams } from 'react-router'
import { getCrafts, getProfessions } from '../api/client'
import type { Craft, CraftBuy, Profession, Skill } from '../api/types'
import { ItemIcon, ItemName } from '../components/ItemIcon'
import { ItemLink } from '../components/ItemTooltip'
import { FEW_SALES, formatAge, formatCount, formatEvery, formatMoney } from '../lib/format'
import { canLearn, parseSkill, SKILLS } from '../lib/skill'

const MOST_CRAFTS = 1000 // where the analyzer stops counting

export function CraftingPage() {
  return (
    <>
      <h1>Crafting profit</h1>
      <p>Buy the reagents, craft, and sell at auction. Open a recipe to see what each reagent costs.</p>
      <Professions />
      <Method />
    </>
  )
}

function Method() {
  return (
    <details className="note">
      <summary>How this is worked out</summary>
      <ul>
        <li>The sale price is what the item sold for lately, or the lowest listing now if that's less.</li>
        <li>The auction house's cut is taken off, but not the deposit, which we can't work out yet.</li>
        <li>Profit a day assumes you make a quarter of the item's sales. That share is a guess.</li>
        <li>A recipe with a cooldown counts for one character who crafts it each time it's ready.</li>
        <li>
          The skill a recipe needs is exact if an item teaches it. "About" marks a guess from when the recipe turns yellow, which can
          be 25 off or more.
        </li>
        <li>For 30 recipes that use an enchanting essence, the game's data doesn't say how many, so their cost is too low.</li>
      </ul>
    </details>
  )
}

// The profession and skill live in the URL, so Back, shared links and changing the house keep them.
function Professions() {
  const [params, setParams] = useSearchParams()
  const { data, error, isPending } = useQuery({
    queryKey: ['professions'],
    queryFn: ({ signal }) => getProfessions(signal),
  })

  if (isPending) return <p className="note">Loading…</p>
  if (error) return <p role="alert">The professions didn't load. Try again in a minute.</p>
  const chosen = data.find((p) => String(p.id) === params.get('profession')) ?? data[0]
  if (!chosen) return <p>No recipes yet.</p>
  const skill = parseSkill(params.get('skill'))
  return (
    <>
      <label className="variant">
        Profession
        <select value={chosen.id} onChange={(e) => setParams({ profession: e.target.value }, { replace: true })}>
          {data.map((p) => (
            <option key={p.id} value={p.id}>
              {p.name}
            </option>
          ))}
        </select>
      </label>
      <label className="variant">
        My skill
        <select value={skill ?? ''} onChange={(e) => setParams(pageParams(chosen.id, e.target.value), { replace: true })}>
          <option value="">Any</option>
          {SKILLS.map((s) => (
            <option key={s} value={s}>
              {s}
            </option>
          ))}
        </select>
      </label>
      <Crafts profession={chosen} skill={skill} />
    </>
  )
}

function pageParams(professionId: number, skill: number | string | null): Record<string, string> {
  return { profession: String(professionId), ...(skill && { skill: String(skill) }) }
}

function Crafts({ profession, skill }: { profession: Profession; skill: number | null }) {
  const { houseId = '' } = useParams()
  const [now] = useState(Date.now) // when the page opened
  const { data, error, isPending } = useQuery({
    queryKey: ['crafts', houseId, profession.id],
    queryFn: ({ signal }) => getCrafts(houseId, profession.id, signal),
  })

  if (isPending) return <p className="note">Loading…</p>
  if (error) return <p role="alert">The recipes didn't load. Try again in a minute.</p>
  if (!data?.updatedAt) return <p>We can't work out a profit for any of these recipes here right now.</p>
  const unknown = profession.recipes - data.crafts.length
  const shown = data.crafts.filter((craft) => canLearn(craft.skill, skill))
  const tooHard = data.crafts.length - shown.length
  const query = String(new URLSearchParams(pageParams(profession.id, skill)))
  return (
    <>
      <p className="note">Prices from {formatAge(Date.parse(data.updatedAt), now)}. Most profit a day first.</p>
      <ul className="crafts">
        {shown.map((craft) => (
          <Recipe key={craft.recipeId} houseId={houseId} query={query} craft={craft} />
        ))}
      </ul>
      {tooHard > 0 && (
        <p className="note">
          {formatCount(tooHard)} {tooHard === 1 ? 'recipe needs' : 'recipes need'} more skill than {skill}.
        </p>
      )}
      {unknown > 0 && (
        <p className="note">
          {formatCount(unknown)} more {unknown === 1 ? 'recipe is' : 'recipes are'} left out, because a reagent isn't for sale or
          the item has no price.
        </p>
      )}
    </>
  )
}

interface RecipeProps {
  houseId: string
  query: string // of this page, to come back to
  craft: Craft
}

function Recipe({ houseId, query, craft }: RecipeProps) {
  const [open, setOpen] = useState(false)
  return (
    <li>
      <details onToggle={(e) => setOpen(e.currentTarget.open)}>
        <summary>
          <ItemIcon item={craft.product} />
          <span className="name">
            <ItemName item={craft.product} />
            <span className="note">
              {craft.skill && `${describeSkill(craft.skill)}. `}
              {describeSales(craft)}
            </span>
          </span>
          <span className="price">
            {craft.perDay === null ? 'Not known yet' : `${formatMoney(craft.perDay)} a day`}
            <span className="note">
              {formatMoney(craft.profit)} a craft{craft.cooldown && `, ${formatEvery(craft.cooldown.minutes)}`}
            </span>
          </span>
        </summary>
        {open && <Breakdown houseId={houseId} query={query} craft={craft} />}
      </details>
    </li>
  )
}

function describeSkill({ level, estimated }: Skill): string {
  return `Skill ${estimated ? 'about ' : ''}${level}`
}

const SALES_DAYS = 14

function describeSales({ asking, sold }: Craft): string {
  if (sold === null) return 'Sales not known yet'
  if (asking || sold === 0) return 'No recent sales, so this uses the asking price'
  if (sold < FEW_SALES) return `Rough guess: only ${formatCount(sold)} sold in ${SALES_DAYS} days`
  if (sold < SALES_DAYS) return `${formatCount(sold)} sold in ${SALES_DAYS} days`
  return `About ${formatCount(Math.round(sold / SALES_DAYS))} sold a day`
}

// The sum from sale price to profit, for one craft.
function Breakdown({ houseId, query, craft }: RecipeProps) {
  const back = { from: 'crafting', query }
  const makes = craft.varies ? `about ${craft.makes}` : craft.makes
  return (
    <div className="breakdown">
      <table>
        <tbody>
          {craft.reagents.map((reagent) => (
            <tr key={reagent.id}>
              <th scope="row">
                {formatCount(reagent.units)} ×{' '}
                <ItemLink item={reagent} to={`/houses/${houseId}/items/${reagent.id}`} state={back}>
                  {reagent.name}
                </ItemLink>
                <span className="note">{whereToBuy(reagent)}</span>
              </th>
              <td>{formatMoney(reagent.cost)}</td>
            </tr>
          ))}
          <tr className="total">
            <th scope="row">Reagents for one craft</th>
            <td>{formatMoney(craft.cost)}</td>
          </tr>
          <tr>
            <th scope="row">
              {craft.asking ? 'Asking price' : 'Sale price'}
              {craft.makes > 1 && ` of ${makes}, at ${formatMoney(craft.salePrice)} each`}
            </th>
            <td>{formatMoney(craft.salePrice * craft.makes)}</td>
          </tr>
          <tr>
            <th scope="row">After the auction house's cut</th>
            <td>{formatMoney(craft.profit + craft.cost)}</td>
          </tr>
          <tr className="total">
            <th scope="row">Profit</th>
            <td>{formatMoney(craft.profit)}</td>
          </tr>
        </tbody>
      </table>
      <p className="note">{describeSupply(craft.profitable)}</p>
      {craft.cooldown?.shared && (
        <p className="note">Most transmutes share a cooldown: after one, the others have to wait too. So don't add up their profits.</p>
      )}
      <ItemLink item={craft.product} to={`/houses/${houseId}/items/${craft.product.id}`} state={back}>
        Prices and history of {craft.product.name}
      </ItemLink>
    </div>
  )
}

function whereToBuy({ units, vendorUnits }: CraftBuy): string {
  if (vendorUnits === 0) return 'At auction'
  if (vendorUnits === units) return 'From a vendor'
  return `${formatCount(units - vendorUnits)} at auction, ${formatCount(vendorUnits)} from a vendor`
}

// Each craft can cost more than the last, as the cheap reagents run out.
function describeSupply(profitable: number): string {
  if (profitable === 0) return 'Not worth crafting at these prices.'
  if (profitable === 1) return 'Only the first craft makes a profit, as reagents get more expensive.'
  if (profitable >= MOST_CRAFTS) return `At least ${formatCount(MOST_CRAFTS)} crafts in a row make a profit.`
  return `${formatCount(profitable)} crafts in a row make a profit, before reagents cost too much or run out.`
}
