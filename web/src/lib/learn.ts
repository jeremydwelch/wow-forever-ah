import type { Place, RecipeSource, Side } from '../api/types'

const KINDS: Record<RecipeSource['kind'], string> = {
  profession: 'comes with the profession',
  trainer: 'from a trainer',
  vendor: 'from a vendor',
  quest: 'from a quest',
  drop: 'from a drop',
}

// Where a recipe is learned, such as "from a trainer or from a Horde vendor (for
// Merchant's Favor)". Empty when nobody has recorded it.
export function describeLearnFrom(sources: RecipeSource[]): string {
  return sources.map(describe).join(' or ')
}

function describe(source: RecipeSource): string {
  if (source.kind !== 'vendor') return KINDS[source.kind]
  const details = [source.cost && `for ${source.cost}`, source.limited && 'limited stock'].filter(Boolean)
  const vendor = source.faction ? `from ${source.faction === 'Alliance' ? 'an' : 'a'} ${source.faction} vendor` : KINDS.vendor
  return details.length ? `${vendor} (${details.join(', ')})` : vendor
}

// The ways to learn a recipe besides a drop, for where the drops are listed with how often.
export function withoutDrops(sources: RecipeSource[]): RecipeSource[] {
  return sources.filter((source) => source.kind !== 'drop')
}

const PLACES: Record<RecipeSource['kind'], string> = {
  profession: '',
  trainer: 'Trainers',
  vendor: 'Vendors',
  quest: 'Quests',
  drop: 'Drops from',
}

// Who or what to go to, a line for each way to learn a recipe, such as "Trainers: Arnok (Orgrimmar)".
// A side leaves out the other side's places. Without one they're all listed, each with its side.
export function describePlaces(sources: RecipeSource[], side?: Side): string[] {
  return sources.flatMap((source) => {
    const places = (source.places ?? []).filter((place) => !side || !place.faction || place.faction === side)
    if (places.length === 0) return []
    return [`${PLACES[source.kind]}: ${places.map((place) => describePlace(place, !side)).join(', ')}`]
  })
}

function describePlace({ name, zone, faction }: Place, withSide: boolean): string {
  const details = [zone, withSide && faction].filter(Boolean)
  return details.length ? `${name} (${details.join(', ')})` : name
}
