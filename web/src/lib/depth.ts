import type { LadderStep } from '../api/types'

// The API sends at most this many price steps. With fewer, they're all of them.
const MAX_STEPS = 50

export interface Purchase {
  cost: number
  next: number | null // the lowest price left afterwards; null if none of the known steps are left
}

// What the cheapest units cost. Null if the known steps don't have that many.
export function buy(steps: LadderStep[], units: number): Purchase | null {
  let cost = 0
  let missing = units
  for (const step of steps) {
    if (missing < step.units) return { cost: cost + missing * step.price, next: step.price }
    cost += step.units * step.price
    missing -= step.units
  }
  return missing === 0 ? { cost, next: null } : null
}

export interface Queue {
  cheaper: number
  same: number
  more: boolean // there may be others too, above the known steps
}

// The units for sale that compete with a listing at this price.
export function unitsAhead(steps: LadderStep[], price: number): Queue {
  return {
    cheaper: countUnits(steps.filter((s) => s.price < price)),
    same: countUnits(steps.filter((s) => s.price === price)),
    more: hasMore(steps) && steps.every((s) => s.price < price),
  }
}

export function countUnits(steps: LadderStep[]): number {
  return steps.reduce((sum, s) => sum + s.units, 0)
}

export function hasMore(steps: LadderStep[]): boolean {
  return steps.length >= MAX_STEPS
}
