import { useQuery } from '@tanstack/react-query'
import { Link, Outlet, useLocation, useNavigate, useParams } from 'react-router'
import { getHouses } from '../api/client'
import { houseLabel, saveHouse, sortHouses } from '../lib/house'

export function Layout() {
  const { houseId, itemId } = useParams()
  return (
    <>
      <header>
        <div className="bar">
          <Link className="site" to={`/houses/${houseId}`}>
            Auction House Analysis
          </Link>
          <HousePicker houseId={Number(houseId)} itemId={itemId} />
        </div>
      </header>
      <main className="page">
        <Outlet />
      </main>
      <footer className="page note">Data from the Blizzard API. Not affiliated with or endorsed by Blizzard.</footer>
    </>
  )
}

// Changing the house keeps the item you're looking at.
function HousePicker({ houseId, itemId }: { houseId: number; itemId: string | undefined }) {
  const navigate = useNavigate()
  const { search: query, state } = useLocation()
  const { data: houses = [] } = useQuery({ queryKey: ['houses'], queryFn: ({ signal }) => getHouses(signal) })

  function pick(id: number) {
    saveHouse(id)
    void navigate(itemId ? `/houses/${id}/items/${itemId}` : `/houses/${id}${query}`, { state })
  }

  return (
    <label className="house">
      Auction house
      <select value={houseId} onChange={(e) => pick(Number(e.target.value))}>
        {sortHouses(houses).map((h) => (
          <option key={h.id} value={h.id}>
            {houseLabel(h)}
          </option>
        ))}
      </select>
    </label>
  )
}
