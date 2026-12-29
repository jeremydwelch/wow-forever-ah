import { useQuery } from '@tanstack/react-query'
import { Link, Outlet, useNavigate, useParams } from 'react-router'
import { getHouses } from '../api/client'
import { houseLabel, saveHouse } from '../lib/house'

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
      <footer className="page note">Sample data: every price here is made up.</footer>
    </>
  )
}

// Changing the house keeps the item you're looking at.
function HousePicker({ houseId, itemId }: { houseId: number; itemId: string | undefined }) {
  const navigate = useNavigate()
  const { data: houses = [] } = useQuery({ queryKey: ['houses'], queryFn: getHouses })

  function pick(id: number) {
    saveHouse(id)
    const search = itemId ? '' : window.location.search
    void navigate(`/houses/${id}${itemId ? `/items/${itemId}` : ''}${search}`)
  }

  return (
    <label className="house">
      Auction house
      <select value={houseId} onChange={(e) => pick(Number(e.target.value))}>
        {houses.map((h) => (
          <option key={h.id} value={h.id}>
            {houseLabel(h)}
          </option>
        ))}
      </select>
    </label>
  )
}
