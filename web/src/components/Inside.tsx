import { Link, useLocation, useParams } from 'react-router'
import type { Inside as InsideData } from '../api/types'
import { formatCount, formatMoney, formatShare } from '../lib/format'
import { describeFound, describeInside, knowsWorth } from '../lib/inside'
import { ItemName } from './ItemName'

// What opening a container gives. It says what one is worth only if players opened enough.
export function Inside({ inside }: { inside: InsideData }) {
  const { houseId } = useParams()
  const { state } = useLocation() // kept, for the way back to the list
  const worth = knowsWorth(inside)
  return (
    <>
      <p>{describeInside(inside)}</p>
      <ul className="inside">
        {inside.items.map((item) => (
          <li key={item.id}>
            <div>
              <Link to={`/houses/${houseId}/items/${item.id}`} state={state}>
                <ItemName item={item} />
              </Link>
              <span className="note">{describeFound(item, inside.opened)}</span>
            </div>
            {worth && item.each !== null && <span>{formatShare(item.adds)}</span>}
          </li>
        ))}
        {inside.coins > 0 && (
          <li>
            <div>Coins</div>
            {worth && <span>{formatMoney(inside.coins)}</span>}
          </li>
        )}
      </ul>
      {inside.others > 0 && (
        <p className="note">
          {formatCount(inside.others)} more {inside.others === 1 ? 'item was' : 'items were'} found that we don't know, and {inside.others === 1 ? "isn't" : "aren't"} counted.
        </p>
      )}
    </>
  )
}
