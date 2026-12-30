import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useDeferredValue } from 'react'
import { Link, Navigate, useParams, useSearchParams } from 'react-router'
import { searchItems } from '../api/client'
import type { ItemSummary } from '../api/types'
import { ItemIcon, ItemName } from '../components/ItemIcon'
import { ItemLink } from '../components/ItemTooltip'
import { Sparkline } from '../components/Sparkline'
import { formatCount, formatPrice } from '../lib/format'
import { savedHouse } from '../lib/house'

const MIN_LETTERS = 2

export function HomeRedirect() {
  return <Navigate replace to={`/houses/${savedHouse()}`} />
}

export function NotFound() {
  return (
    <p className="page">
      There's no page here. <Link to="/">Search for an item</Link>
    </p>
  )
}

// The search text lives in the URL, so Back and shared links work.
export function SearchPage() {
  const { houseId = '' } = useParams()
  const [params, setParams] = useSearchParams()
  const text = params.get('search') ?? ''

  return (
    <>
      <h1>Look up an item</h1>
      <input
        className="search"
        type="search"
        aria-label="Item name"
        maxLength={100}
        placeholder="Try “cloth” or “copper”"
        autoFocus
        value={text}
        onFocus={(e) => e.target.select()} // so typing starts a new search
        onChange={(e) => setParams(e.target.value ? { search: e.target.value } : {}, { replace: true })}
      />
      <Results houseId={houseId} text={text.trim()} />
    </>
  )
}

function Results({ houseId, text }: { houseId: string; text: string }) {
  const wanted = useDeferredValue(text)
  const { data, error } = useQuery({
    queryKey: ['search', houseId, wanted],
    queryFn: ({ signal }) => searchItems(houseId, wanted, signal), // typing on cancels it
    enabled: wanted.length >= MIN_LETTERS,
    placeholderData: keepPreviousData, // no flicker between letters
  })

  if (text.length < MIN_LETTERS) return <p className="note">Type at least {MIN_LETTERS} letters of an item's name.</p>
  if (error) return <p role="alert">The search didn't work. Try again in a minute.</p>
  if (!data) return <p className="note">Searching…</p>
  if (data.length === 0) return <p>No item here has “{text}” in its name.</p>
  return (
    <>
      <p className="note">Graphs show the lowest price each day, for up to 30 days.</p>
      <ul className="results">
        {data.map((item) => (
          <Result key={item.id} houseId={houseId} item={item} text={text} />
        ))}
      </ul>
    </>
  )
}

function Result({ houseId, item, text }: { houseId: string; item: ItemSummary; text: string }) {
  return (
    <li>
      <ItemLink item={item} to={`/houses/${houseId}/items/${item.id}`} state={{ search: text }}>
        <ItemIcon item={item} />
        <span className="name">
          <ItemName item={item} />
          <span className="note">{formatCount(item.units)} for sale</span>
        </span>
        <Sparkline values={item.trend} label="Lowest price each day" />
        <span className="price">{item.units === 0 ? 'None listed' : formatPrice(item.low)}</span>
      </ItemLink>
    </li>
  )
}
