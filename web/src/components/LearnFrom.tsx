import { useParams } from 'react-router'
import type { RecipeSource } from '../api/types'
import { houseSide } from '../lib/house'
import { describePlaces } from '../lib/learn'

// Who teaches, sells or drops a recipe, for a player on this house's side.
export function LearnFrom({ sources }: { sources: RecipeSource[] }) {
  const { houseId } = useParams()
  return describePlaces(sources, houseSide(Number(houseId))).map((line) => (
    <p key={line} className="note">
      {line}
    </p>
  ))
}
