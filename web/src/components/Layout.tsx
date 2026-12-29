import { Link, Outlet, useLocation, useNavigate, useParams } from 'react-router'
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
          <HousePicker house={Number(house)} itemId={itemId} />
        </div>
      </header>
      <main className="page">
        <Outlet />
      </main>
      <footer className="page note">Data from the Blizzard API. Not affiliated with or endorsed by Blizzard.</footer>
    </>
  )
}

const FACTION_OPTIONS = FACTIONS.map((f) => ({ value: f, label: f }))
const RULESET_OPTIONS = RULESETS.map((r) => ({ value: r, label: r }))

// Changing the house keeps the item you're looking at, and changing one half keeps the other.
function HousePicker({ house, itemId }: { house: number; itemId: string | undefined }) {
  const navigate = useNavigate()
  const { search: query, state } = useLocation()
  const choice = houseChoice(house)

  function pick(change: Partial<Choice>) {
    const id = houseId({ faction: 'Horde', ruleset: 'Normal', ...choice, ...change })
    saveHouse(id)
    void navigate(itemId ? `/houses/${id}/items/${itemId}` : `/houses/${id}${query}`, { state })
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
