import { Link, NavLink, Outlet, useLocation, useNavigate, useParams } from 'react-router'
import { type Choice, FACTIONS, houseChoice, houseId, RULESETS, saveHouse } from '../lib/house'
import { ButtonGroup } from './ButtonGroup'

export function Layout() {
  const { houseId: house, itemId } = useParams()
  return (
    <>
      <header>
        <div className="bar">
          <Link className="site" to={`/houses/${house}`}>
            Auction House Analysis
          </Link>
          <nav>
            <NavLink to={`/houses/${house}`} end>
              Search
            </NavLink>
            <NavLink to={`/houses/${house}/flips`}>Flips</NavLink>
            <NavLink to={`/houses/${house}/vendor`}>Vendor deals</NavLink>
            <NavLink to={`/houses/${house}/crafting`}>Crafting</NavLink>
          </nav>
          <HousePicker house={Number(house)} itemId={itemId} />
        </div>
      </header>
      <main className="page">
        <Outlet />
      </main>
      <footer className="page note">
        Data from the Blizzard API. Not affiliated with or endorsed by Blizzard. Trainers, vendors, drops, what's in containers and where recipes come from are adapted from data by{' '}
        <a href="https://efficient.games">Efficient Games</a>, licensed under{' '}
        <a href="https://creativecommons.org/licenses/by/4.0/">CC BY 4.0</a>.{' '}
        <Link to={`/houses/${house}/status`}>How old are the prices?</Link>
      </footer>
    </>
  )
}

const FACTION_OPTIONS = FACTIONS.map((f) => ({ value: f, label: f }))
const RULESET_OPTIONS = RULESETS.map((r) => ({ value: r, label: r }))

// Changing the house keeps the page you're on, and changing one half keeps the other.
function HousePicker({ house, itemId }: { house: number; itemId: string | undefined }) {
  const navigate = useNavigate()
  const { pathname, search: query, state } = useLocation()
  const choice = houseChoice(house)

  function pick(change: Partial<Choice>) {
    const id = houseId({ faction: 'Horde', ruleset: 'Normal', ...choice, ...change })
    saveHouse(id)
    const page = pathname.replace(/^\/houses\/[^/]+/, `/houses/${id}`)
    void navigate(itemId ? page : page + query, { state }) // the other house may not have the item's variant
  }

  return (
    <div className="house">
      <ButtonGroup
        label="Faction"
        options={FACTION_OPTIONS}
        value={choice?.faction}
        onPick={(faction) => pick({ faction })}
      />
      <ButtonGroup
        label="Ruleset"
        options={RULESET_OPTIONS}
        value={choice?.ruleset}
        onPick={(ruleset) => pick({ ruleset })}
      />
    </div>
  )
}
