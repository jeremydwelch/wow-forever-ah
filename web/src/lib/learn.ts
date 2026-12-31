import type { RecipeSource } from '../api/types'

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
