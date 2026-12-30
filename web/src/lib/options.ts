import type { CraftStep, ItemBase, Option } from '../api/types'

const FIRST_OPTIONS = 5
const FIRST_TICKS = 8

// The item IDs in the page's address, such as "2320,2589". Anything else in it is left out.
export function parseHave(text: string | null): number[] {
  const ids = (text ?? '').split(',').map(Number)
  return [...new Set(ids.filter((id) => Number.isInteger(id) && id > 0))].sort((a, b) => a - b)
}

export function toggle(have: number[], id: number): number[] {
  return have.includes(id) ? have.filter((other) => other !== id) : [...have, id].sort((a, b) => a - b)
}

export function optionKey(option: Option): string {
  return option.crafts.map((step) => step.recipeId).join('-') || (option.vendor ? 'vendor' : 'auction')
}

// The best options, and always the ways to sell the item as it is.
export function firstOptions(options: Option[]): Option[] {
  return options.filter((option, i) => i < FIRST_OPTIONS || option.crafts.length === 0)
}

// The one to recommend. An asking price alone is no reason to, and neither is a loss.
export function bestOption(options: Option[]): Option | null {
  const best = options[0]
  return best && !best.asking && best.each > 0 ? best : null
}

// The reagents to offer: all that are ticked, and the first few others whose name has the text.
export function ticksToShow(reagents: ItemBase[], have: number[], text: string): ItemBase[] {
  const wanted = text.trim().toLowerCase()
  const others = reagents.filter((r) => !have.includes(r.id) && r.name.toLowerCase().includes(wanted)).slice(0, FIRST_TICKS)
  return reagents.filter((r) => have.includes(r.id) || others.includes(r))
}

// The money in one craft of a step, in copper.
export interface StepSum {
  step: CraftStep
  from: ItemBase // what the step uses up: the item, or what the step before made
  earned: number // what the product is sold for, or is worth to the next step
  left: number // after buying the other reagents
  each: number // left, for each unit used
}

// Each step's sum, in the order you craft them. They're worked out from the last,
// because what a step makes is worth what the next one earns with it.
export function stepSums(item: ItemBase, { crafts, afterCut }: Option): StepSum[] {
  const sums: StepSum[] = []
  let worth = afterCut
  for (const [i, step] of [...crafts.entries()].reverse()) {
    const earned = worth * step.makes
    const left = earned - step.others.reduce((total, other) => total + other.cost, 0)
    worth = left / step.uses
    sums.unshift({ step, from: crafts[i - 1]?.product ?? item, earned, left, each: worth })
  }
  return sums
}
