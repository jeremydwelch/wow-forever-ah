import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, useParams, useSearchParams } from 'react-router'
import { getCrafts, getProfessions } from '../api/client'
import type { Craft, Profession } from '../api/types'
import { ItemIcon } from '../components/ItemIcon'
import { ItemName } from '../components/ItemName'
import { formatAge, formatCount, formatEvery, formatMoney } from '../lib/format'
import { savedWithout, splitProfessions } from '../lib/professions'
import { describeDemand } from '../lib/sales'
import { canLearn, describeSkill, parseSkill, SKILLS } from '../lib/skill'
import { whereToBuy } from '../lib/sources'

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
        <li>The auction house's cut is taken off, but not the deposit, which you get back if the item sells.</li>
        <li>
          How many sell a day comes from the last 14 days. We take the number that sold at this price or more on 80% of them (high
          confidence), or 60% for items that don't stack (medium), and count a quarter of it as yours. The quarter is a guess.
        </li>
        <li>Profit a day is for that many. If reagents get too expensive first, it stops at the last craft that pays.</li>
        <li>A recipe with a cooldown counts for one character who crafts it each time it's ready.</li>
        <li>
          The skill a recipe needs is what the item or trainer that teaches it asks. "About" marks a guess from when the recipe
          turns yellow, for trainers nobody has recorded yet. It can be 25 off or more.
        </li>
        <li>
          Select an item's name for its own page: where to learn the recipe, what drops the item, and its prices over time.
        </li>
        <li>To list your own professions first here, choose them on any item's page, under "Recipes from".</li>
        <li>For 30 recipes that use an enchanting essence, the game's data doesn't say how many, so their cost is too low.</li>
      </ul>
    </details>
  )
}

// The profession and skill live in the URL, so Back, shared links and changing the house keep them.
// Without one there, it's the first of the visitor's own, as chosen on an item's page.
function Professions() {
  const [params, setParams] = useSearchParams()
  const [without] = useState(savedWithout)
  const { data, error, isPending } = useQuery({
    queryKey: ['professions'],
    queryFn: ({ signal }) => getProfessions(signal),
  })

  if (isPending) return <p className="note">Loading…</p>
  if (error) return <p role="alert">The professions didn't load. Try again in a minute.</p>
  const { mine, others } = splitProfessions(data, without)
  const chosen = data.find((p) => String(p.id) === params.get('profession')) ?? mine[0]
  if (!chosen) return <p>No recipes yet.</p>
  const skill = parseSkill(params.get('skill'))
  return (
    <>
      <label className="variant">
        Profession
        <select value={chosen.id} onChange={(e) => setParams({ profession: e.target.value }, { replace: true })}>
          {others.length === 0 ? (
            <ProfessionOptions professions={mine} />
          ) : (
            <>
              <optgroup label="My professions">
                <ProfessionOptions professions={mine} />
              </optgroup>
              <optgroup label="Others">
                <ProfessionOptions professions={others} />
              </optgroup>
            </>
          )}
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

function ProfessionOptions({ professions }: { professions: Profession[] }) {
  return professions.map((p) => (
    <option key={p.id} value={p.id}>
      {p.name}
    </option>
  ))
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
  const rare = shown.filter((craft) => craft.sells === 0)
  const tooHard = data.crafts.length - shown.length
  const query = String(new URLSearchParams(pageParams(profession.id, skill)))
  return (
    <>
      <p className="note">Prices from {formatAge(Date.parse(data.updatedAt), now)}. Most profit a day first.</p>
      <Recipes houseId={houseId} query={query} crafts={shown.filter((craft) => craft.sells !== 0)} />
      {rare.length > 0 && (
        <>
          <h2>May not sell in a day</h2>
          <p className="note">Few buyers pay this much. Those that sell more often, for more profit, are first.</p>
          <Recipes houseId={houseId} query={query} crafts={rare} />
        </>
      )}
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

function Recipes({ houseId, query, crafts }: { houseId: string; query: string; crafts: Craft[] }) {
  if (crafts.length === 0) return null
  return (
    <ul className="crafts">
      {crafts.map((craft) => (
        <Recipe key={craft.recipeId} houseId={houseId} query={query} craft={craft} />
      ))}
    </ul>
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
            <Link to={`/houses/${houseId}/items/${craft.product.id}`} state={{ from: 'crafting', query }}>
              <ItemName item={craft.product} />
            </Link>
            <span className="note">
              {craft.skill && `${describeSkill(craft.skill)}. `}
              {describeDemand(craft)}
            </span>
          </span>
          <span className="price">
            {craft.sells ? `${formatMoney(craft.perDay ?? 0)} a day` : `${formatMoney(craft.profit)} a craft`}
            <span className="note">
              {[craft.sells ? `${formatMoney(craft.profit)} a craft` : '', craft.cooldown ? formatEvery(craft.cooldown.minutes) : '']
                .filter(Boolean)
                .join(', ')}
            </span>
          </span>
        </summary>
        {open && <Breakdown houseId={houseId} query={query} craft={craft} />}
      </details>
    </li>
  )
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
                <Link to={`/houses/${houseId}/items/${reagent.id}`} state={back}>
                  <ItemName item={reagent} />
                </Link>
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
    </div>
  )
}

// Each craft can cost more than the last, as the cheap reagents run out.
function describeSupply(profitable: number): string {
  if (profitable === 0) return 'Not worth crafting at these prices.'
  if (profitable === 1) return 'Only the first craft makes a profit, as reagents get more expensive.'
  if (profitable >= MOST_CRAFTS) return `At least ${formatCount(MOST_CRAFTS)} crafts in a row make a profit.`
  return `${formatCount(profitable)} crafts in a row make a profit, before reagents cost too much or run out.`
}
