import type { CraftStep, ItemBase, Option, UsefulReagent } from '../api/types'

const FIRST_OPTIONS = 10
const FIRST_TICKS = 8

// Saved IDs, such as "2320,2589". Anything else in the text is left out.
export function parseIds(text: string | null): number[] {
  const ids = (text ?? '').split(',').map(Number)
  return [...new Set(ids.filter((id) => Number.isInteger(id) && id > 0))].sort((a, b) => a - b)
}

export function toggle(ids: number[], id: number): number[] {
  return ids.includes(id) ? ids.filter((other) => other !== id) : [...ids, id].sort((a, b) => a - b)
}

export function optionKey(option: Option): string {
  return option.crafts.map((step) => step.recipeId).join('-') || (option.vendor ? 'vendor' : 'auction')
}

export function usesTicked(option: Option): boolean {
  return option.crafts.some((step) => step.others.some((other) => other.have))
}

// The best options, the best that use a ticked reagent (so a tick shows what it
// changed), and always the ways to sell the item as it is.
export function firstOptions(options: Option[]): Option[] {
  const ticked = options.filter(usesTicked).slice(0, FIRST_OPTIONS)
  return options.filter((option, i) => i < FIRST_OPTIONS || ticked.includes(option) || option.crafts.length === 0)
}

// The one to recommend. An asking price alone is no reason to, and neither is a loss,
// or a sale that may not come in a day.
export function bestOption(options: Option[]): Option | null {
  return options.find((option) => option.sells !== 0 && !option.asking && option.each > 0) ?? null
}

// One that earns more than the best, but may not sell in a day.
export function slowOption(options: Option[], best: Option | null): Option | null {
  return options.find((option) => option.sells === 0 && !option.asking && option.each > (best?.each ?? 0)) ?? null
}

// The reagents to offer: all that are ticked, and the first few others. Without a
// text to find, those that no option needs are left out.
export function ticksToShow(reagents: UsefulReagent[], have: number[], text: string): UsefulReagent[] {
  const wanted = text.trim().toLowerCase()
  const matches = (r: UsefulReagent) => (wanted ? r.name.toLowerCase().includes(wanted) : r.uses > 0)
  const others = reagents.filter((r) => !have.includes(r.id) && matches(r)).slice(0, FIRST_TICKS)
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

// The fewest whole crafts that use up everything the steps make.
export interface Batch {
  uses: number // units of the item
  makes: number // units of what's sold
  varies: boolean // makes is an average
  earned: number // in copper
}

// Null if there's nothing to craft.
export function batchOf(item: ItemBase, option: Option): Batch | null {
  const [first, ...rest] = option.crafts
  if (!first) return null
  let uses = first.uses
  let makes = first.makes
  for (const step of rest) {
    const times = step.uses / commonDivisor(makes, step.uses) // so that the next step has no part crafts
    uses *= times
    makes = ((makes * times) / step.uses) * step.makes
  }
  const each = stepSums(item, option)[0]!.each // not rounded, unlike option.each
  return { uses, makes, varies: option.crafts.some((step) => step.varies), earned: each * uses }
}

function commonDivisor(a: number, b: number): number {
  return b === 0 ? a : commonDivisor(b, a % b)
}
