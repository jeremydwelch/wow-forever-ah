import type { ItemBase } from '../api/types'

export function ItemIcon({ item }: { item: ItemBase }) {
  if (item.iconUrl) return <img className="icon" src={item.iconUrl} alt="" loading="lazy" />
  return (
    <span className="icon" aria-hidden="true">
      {item.name.charAt(0)}
    </span>
  )
}

export function ItemName({ item }: { item: ItemBase }) {
  return <span className={`quality-${item.quality.toLowerCase()}`}>{item.name}</span>
}
