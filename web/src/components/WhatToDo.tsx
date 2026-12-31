import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState, type ReactNode } from 'react'
import { Link, useLocation, useParams, useSearchParams } from 'react-router'
import { getOptions, getProfessions } from '../api/client'
import type { CraftStep, ItemBase, Option, OtherReagent, UsefulReagent } from '../api/types'
import { formatCount, formatEvery, formatShare } from '../lib/format'
import { batchOf, bestOption, firstOptions, optionKey, parseIds, slowOption, stepSums, ticksToShow, toggle, usesTicked, type StepSum } from '../lib/options'
import { describeProfessions, savedWithout, saveWithout } from '../lib/professions'
import { describeDemand } from '../lib/sales'
import { describeSkill } from '../lib/skill'
import { whereToBuy } from '../lib/sources'
import { Inside } from './Inside'
import { ItemIcon } from './ItemIcon'
import { ItemName } from './ItemName'

// What an item earns if you sell it, or craft it into something else. Give it a key
// for each house and item: until new options arrive, it shows the last ones.
export function WhatToDo({ item }: { item: ItemBase }) {
  const { houseId = '' } = useParams()
  const [params, setParams] = useSearchParams()
  const { state } = useLocation() // kept, for the way back to the list
  const have = parseIds(params.get('have')) // in the address, so Back keeps the ticks
  const [without, setWithout] = useState(savedWithout) // the same for every item
  const { data, error } = useQuery({
    queryKey: ['options', houseId, item.id, have, without],
    queryFn: ({ signal }) => getOptions(houseId, item.id, { have, without }, signal),
    placeholderData: keepPreviousData, // no flash when a tick changes the order
  })

  function tick(id: number) {
    const next = new URLSearchParams(params)
    next.set('have', toggle(have, id).join(','))
    if (!next.get('have')) next.delete('have')
    setParams(next, { replace: true, state, preventScrollReset: true })
  }

  function switchProfession(id: number) {
    const next = toggle(without, id)
    setWithout(next)
    saveWithout(next)
  }

  if (error) return <p role="alert">What to do with this item didn't load. Try again in a minute.</p>
  if (data === null) return null
  return (
    <section className="uses">
      <h2>What should I do with this item?</h2>
      {!data ? (
        <p className="note">Loading…</p>
      ) : (
        <>
          <Best item={item} options={data.options} />
          {data.inside && <Inside inside={data.inside} />}
          <Professions without={without} toggle={switchProfession} />
          {data.reagents.length > 0 && <Ticks reagents={data.reagents} have={have} tick={tick} />}
          <OptionList item={item} options={data.options} />
          {data.more > 0 && (
            <p className="note">{formatCount(data.more)} more aren't listed: they earn less, or may not sell in a day.</p>
          )}
          {data.unpriced > 0 && (
            <p className="note">
              {formatCount(data.unpriced)} {data.unpriced === 1 ? 'recipe is' : 'recipes are'} left out, because a reagent isn't for
              sale or what it makes has no price.
            </p>
          )}
        </>
      )}
    </section>
  )
}

function Best({ item, options }: { item: ItemBase; options: Option[] }) {
  const option = bestOption(options)
  const slow = slowOption(options, option)
  return (
    <>
      {option ? <Recommended item={item} option={option} /> : <p className="best">Nothing we can count on to sell in a day for a profit.</p>}
      {slow && (
        <p>
          If you can wait: <Title option={slow} />. Earns <strong>{formatShare(slow.each)}</strong> for each {item.name}. {describeAmount(item, slow)}
          {describeDemand(slow)}.
        </p>
      )}
    </>
  )
}

function Recommended({ item, option }: { item: ItemBase; option: Option }) {
  return (
    <>
      <p className="best">
        <Title option={option} />
        {option.crafts.length > 0 && (option.vendor ? ', and sell it to a vendor' : ', and sell it at auction')}
      </p>
      <p>
        Earns <strong>{formatShare(option.each)}</strong> for each {item.name}. {describeAmount(item, option)}
        {describeSale(option)}.
      </p>
    </>
  )
}

function Title({ option }: { option: Option }) {
  const last = option.crafts.at(-1)
  if (!last) return option.vendor ? 'Sell it to a vendor' : 'Sell it at auction'
  return (
    <>
      Make <ItemName item={last.product} />
    </>
  )
}

// How many of the item an option takes, such as "Takes 6 Linen Cloth to make 1. ".
function describeAmount(item: ItemBase, option: Option): string {
  const batch = batchOf(item, option)
  if (!batch) return ''
  return `Takes ${formatCount(batch.uses)} ${item.name} to make ${batch.varies ? 'about ' : ''}${formatCount(batch.makes)}. `
}

function describeSale(option: Option): string {
  return option.vendor ? 'Vendors buy any number' : describeDemand(option)
}

interface ProfessionsProps {
  without: number[]
  toggle: (id: number) => void
}

function Professions({ without, toggle }: ProfessionsProps) {
  const { data } = useQuery({
    queryKey: ['professions'],
    queryFn: ({ signal }) => getProfessions(signal),
  })
  if (!data) return null // the options still work without it
  return (
    <details className="choice">
      <summary>Recipes from {describeProfessions(data, without)}</summary>
      <Checkboxes>
        {data.map((p) => (
          <label key={p.id}>
            <input type="checkbox" checked={!without.includes(p.id)} onChange={() => toggle(p.id)} />
            {p.name}
          </label>
        ))}
      </Checkboxes>
      <p className="note">Turn off what you can't do. This browser remembers it for every item.</p>
    </details>
  )
}

function Checkboxes({ children }: { children: ReactNode }) {
  return <div className="ticks">{children}</div>
}

const FEW_TICKS = 8 // no need to search these

interface TicksProps {
  reagents: UsefulReagent[]
  have: number[]
  tick: (id: number) => void
}

function Ticks({ reagents, have, tick }: TicksProps) {
  const [text, setText] = useState('')
  const shown = ticksToShow(reagents, have, text)
  return (
    <fieldset>
      <legend>Tick what you already have, and it counts as free</legend>
      {(reagents.length > FEW_TICKS || reagents.some((r) => r.uses === 0)) && (
        <input
          type="search"
          aria-label="Find a reagent"
          placeholder={`Find one of ${formatCount(reagents.length)} reagents`}
          value={text}
          onChange={(e) => setText(e.target.value)}
        />
      )}
      <Checkboxes>
        {shown.map((reagent) => (
          <label key={reagent.id}>
            <input type="checkbox" checked={have.includes(reagent.id)} onChange={() => tick(reagent.id)} />
            <ItemName item={reagent} />
            <span className="note">{describeUses(reagent.uses)}</span>
          </label>
        ))}
        {shown.length === 0 && <span className="note">{text.trim() ? 'No reagent has that name.' : 'No option needs any of them.'}</span>}
      </Checkboxes>
    </fieldset>
  )
}

function describeUses(uses: number): string {
  if (uses === 0) return 'in no option'
  return `in ${formatCount(uses)} ${uses === 1 ? 'option' : 'options'}`
}

function OptionList({ item, options }: { item: ItemBase; options: Option[] }) {
  const [all, setAll] = useState(false)
  const first = firstOptions(options)
  const shown = all ? options : first
  const mayNotSell = shown.filter((option) => option.sells === 0)
  return (
    <>
      <p className="note">
        Every option, most earned for each {item.name} first. When you have more than sells in a day, go on to the next one. The item itself counts as free, and you're assumed to have enough. The auction house's cut is taken off, but
        not the deposit, which you get back if it sells.
      </p>
      <OptionRows item={item} options={shown.filter((option) => option.sells !== 0)} />
      {mayNotSell.length > 0 && (
        <>
          <h3>May not sell in a day</h3>
          <OptionRows item={item} options={mayNotSell} />
        </>
      )}
      {first.length < options.length && (
        <button type="button" className="more" onClick={() => setAll(!all)}>
          {all ? 'Show fewer' : `Show all ${formatCount(options.length)}`}
        </button>
      )}
    </>
  )
}

function OptionRows({ item, options }: { item: ItemBase; options: Option[] }) {
  if (options.length === 0) return null
  return (
    <ul className="crafts">
      {options.map((option) => (
        <OptionRow key={optionKey(option)} item={item} option={option} />
      ))}
    </ul>
  )
}

function OptionRow({ item, option }: { item: ItemBase; option: Option }) {
  const [open, setOpen] = useState(false)
  const batch = batchOf(item, option)
  return (
    <li className={option.asking ? 'unsure' : undefined}>
      <details onToggle={(e) => setOpen(e.currentTarget.open)}>
        <summary>
          <ItemIcon item={option.crafts.at(-1)?.product ?? item} />
          <span className="name">
            <span>
              <Title option={option} />
            </span>
            <span className="note">{describeAmount(item, option) + describeOption(option)}</span>
          </span>
          <span className="price">
            {formatShare(option.each)}
            {batch && batch.uses > 1 && (
              <span className="note">
                {formatShare(batch.earned)} for {formatCount(batch.uses)}
              </span>
            )}
          </span>
        </summary>
        {open && <Breakdown item={item} option={option} />}
      </details>
    </li>
  )
}

function describeOption(option: Option): string {
  const { crafts, vendor } = option
  const parts: string[] = []
  if (crafts.length > 1) parts.push(crafts.map((step) => step.product.name).join(' → '))
  if (crafts.length > 0) {
    parts.push([...new Set(crafts.map((step) => step.profession))].join(', '))
    if (vendor) parts.push('Sell it to a vendor')
  }
  if (!vendor || crafts.length === 0) parts.push(describeSale(option))
  if (usesTicked(option)) parts.push('Uses what you have')
  return parts.join('. ')
}

function Breakdown({ item, option }: { item: ItemBase; option: Option }) {
  const { salePrice, afterCut, vendor, crafts } = option
  const sale = vendor ? 'Vendor pays' : `${option.asking ? 'Asking price' : 'Sells for'} ${formatShare(salePrice)}, after the cut`
  if (crafts.length === 0) {
    return (
      <div className="breakdown">
        <table>
          <tbody>
            <Row label={sale} copper={afterCut} />
          </tbody>
        </table>
      </div>
    )
  }
  return (
    <div className="breakdown">
      {stepSums(item, option).map((sum, i) => (
        <Step key={sum.step.recipeId} sum={sum} number={i + 1} steps={crafts.length} sale={sale} />
      ))}
    </div>
  )
}

function Row({ label, copper }: { label: string; copper: number }) {
  return (
    <tr>
      <th scope="row">{label}</th>
      <td>{formatShare(copper)}</td>
    </tr>
  )
}

interface StepProps {
  sum: StepSum
  number: number
  steps: number
  sale: string // how the last step's product is sold
}

function Step({ sum: { step, from, earned, left, each }, number, steps, sale }: StepProps) {
  const makes = step.makes > 1 || step.varies ? `${step.varies ? 'About ' : ''}${formatCount(step.makes)} × ` : ''
  return (
    <table>
      <caption>
        {steps > 1 && `${number}. `}Make <ItemLink item={step.product} />
        <span className="note">{describeStep(step)}</span>
      </caption>
      <tbody>
        <Row label={makes + (number === steps ? sale : `What step ${number + 1} earns with it`)} copper={earned} />
        {step.others.map((other) => (
          <Other key={other.id} other={other} />
        ))}
        {step.uses > 1 && <Row label={`Left, for ${formatCount(step.uses)} × ${from.name}`} copper={left} />}
      </tbody>
      <tbody className="total">
        <Row label={`For each ${from.name}`} copper={each} />
      </tbody>
    </table>
  )
}

function Other({ other }: { other: OtherReagent }) {
  return (
    <tr>
      <th scope="row">
        {formatCount(other.units)} × <ItemLink item={other} />
        <span className="note">{other.have ? 'You have it' : whereToBuy(other)}</span>
      </th>
      <td>{formatShare(-other.cost)}</td>
    </tr>
  )
}

function ItemLink({ item }: { item: ItemBase }) {
  const { houseId } = useParams()
  const { state } = useLocation()
  return (
    <Link to={`/houses/${houseId}/items/${item.id}`} state={state}>
      <ItemName item={item} />
    </Link>
  )
}

function describeStep({ profession, skill, cooldown }: CraftStep): string {
  const parts = [profession]
  if (skill) parts.push(describeSkill(skill).toLowerCase())
  if (cooldown) parts.push(formatEvery(cooldown.minutes))
  return parts.join(', ')
}
