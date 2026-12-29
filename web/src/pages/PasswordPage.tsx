import { useMutation, useQueryClient } from '@tanstack/react-query'
import type { FormEvent } from 'react'
import { logIn } from '../api/client'

// The whole site until it launches, for anyone who isn't signed in.
export function PasswordPage() {
  const queries = useQueryClient()
  const login = useMutation({
    mutationFn: logIn,
    onSuccess: (right) => (right ? queries.resetQueries() : undefined), // asks again, now signed in
  })

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    login.mutate(String(new FormData(event.currentTarget).get('password')))
  }

  return (
    <main className="locked">
      <form onSubmit={submit}>
        <h1>Auction House Analysis</h1>
        <p>This site isn't open yet. Enter the password to look around.</p>
        <label htmlFor="password">Password</label>
        <div className="entry">
          <input id="password" name="password" type="password" autoComplete="current-password" autoFocus required />
          <button type="submit" disabled={login.isPending}>
            {login.isPending ? 'Checking…' : 'Enter'}
          </button>
        </div>
        <p role="alert">{problem(login.data, login.error)}</p>
      </form>
    </main>
  )
}

function problem(right: boolean | undefined, error: Error | null): string {
  if (error) return "The site didn't answer. Try again in a minute."
  return right === false ? "That's not the password." : ''
}
