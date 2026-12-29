import { useQuery } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { getHouses, PasswordNeeded } from '../api/client'
import { PasswordPage } from '../pages/PasswordPage'

// Every screen needs the house list, so fetching it also shows if you're signed in.
export function PasswordGate({ children }: { children: ReactNode }) {
  const { error, isPending } = useQuery({ queryKey: ['houses'], queryFn: ({ signal }) => getHouses(signal) })
  if (isPending) return <p className="note page">Loading…</p>
  if (error instanceof PasswordNeeded) return <PasswordPage />
  return children
}
