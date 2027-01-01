import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { getStatus } from '../api/client'
import { formatAge } from '../lib/format'
import { FACTIONS, houseId, RULESETS } from '../lib/house'
import { isLate } from '../lib/status'

export function StatusPage() {
  return (
    <>
      <h1>How old are the prices?</h1>
      <p>Blizzard updates every auction house once an hour, and we show the new prices about 25 minutes later.</p>
      <Houses />
    </>
  )
}

function Houses() {
  const [now] = useState(Date.now) // when the page opened
  const { data, error, isPending } = useQuery({ queryKey: ['status'], queryFn: ({ signal }) => getStatus(signal) })

  if (isPending) return <p className="note">Loading…</p>
  if (error) return <p role="alert">The status didn't load. Try again in a minute.</p>
  const updates = new Map(data.map((house) => [house.id, Date.parse(house.updatedAt)]))
  return (
    <table className="status">
      <thead>
        <tr>
          <th scope="col">Ruleset</th>
          {FACTIONS.map((faction) => (
            <th key={faction} scope="col">
              {faction}
            </th>
          ))}
        </tr>
      </thead>
      <tbody>
        {RULESETS.map((ruleset) => (
          <tr key={ruleset}>
            <th scope="row">{ruleset}</th>
            {FACTIONS.map((faction) => (
              <td key={faction}>
                <Age updatedAt={updates.get(houseId({ faction, ruleset }))} now={now} />
              </td>
            ))}
          </tr>
        ))}
      </tbody>
    </table>
  )
}

function Age({ updatedAt, now }: { updatedAt: number | undefined; now: number }) {
  if (updatedAt === undefined) return <span className="note">Nothing listed</span>
  const age = formatAge(updatedAt, now)
  return isLate(updatedAt, now) ? <span className="late">{age}, late</span> : age
}
