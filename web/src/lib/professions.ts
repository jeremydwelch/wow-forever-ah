import type { Profession } from '../api/types'
import { parseIds } from './options'

// The professions the visitor turned off are kept, not the ones they have, so
// that nothing is hidden until they choose.
const KEY = 'without-professions'

export function savedWithout(): number[] {
  return parseIds(localStorage.getItem(KEY))
}

export function saveWithout(ids: number[]): void {
  localStorage.setItem(KEY, ids.join(','))
}

export function describeProfessions(professions: Profession[], without: number[]): string {
  const on = professions.filter((p) => !without.includes(p.id))
  if (on.length === professions.length) return 'all professions'
  return on.map((p) => p.name).join(', ') || 'no professions'
}

// The visitor's professions, then the ones they turned off. Turning off all of
// them, or none, leaves nothing to tell apart, so they all count as theirs.
export function splitProfessions(professions: Profession[], without: number[]): { mine: Profession[]; others: Profession[] } {
  const mine = professions.filter((p) => !without.includes(p.id))
  if (mine.length === 0) return { mine: professions, others: [] }
  return { mine, others: professions.filter((p) => without.includes(p.id)) }
}
