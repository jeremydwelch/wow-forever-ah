const count = new Intl.NumberFormat('en-US')

export function formatCount(n: number): string {
  return count.format(n)
}

// Fewer sales than this say little about the price.
export const FEW_SALES = 5

// Copper as "12g 3s 4c", leaving out zero parts. 10,000 copper = 1 gold.
export function formatMoney(copper: number): string {
  if (copper < 0) return `−${formatMoney(-copper)}`
  const parts: [number, string][] = [
    [Math.floor(copper / 10_000), 'g'],
    [Math.floor(copper / 100) % 100, 's'],
    [copper % 100, 'c'],
  ]
  const text = parts.filter(([n]) => n > 0).map(([n, unit]) => count.format(n) + unit)
  return text.join(' ') || '0c'
}

// A share of a price. Tenths of a copper only show below 1 silver, where they matter.
export function formatShare(copper: number): string {
  return formatMoney(Math.abs(copper) < 100 ? Math.round(copper * 10) / 10 : Math.round(copper))
}

export function formatPrice(copper: number | null): string {
  return copper === null ? 'No buyout' : formatMoney(copper)
}

// A chart point's time. Days have no clock time.
export function formatPoint(time: number, step: 'hour' | 'day'): string {
  const day: Intl.DateTimeFormatOptions = { weekday: 'short', month: 'short', day: 'numeric' }
  return new Date(time).toLocaleString(undefined, step === 'day' ? day : { ...day, hour: 'numeric', minute: '2-digit' })
}

export function formatAge(from: number, now: number): string {
  const minutes = Math.max(0, Math.round((now - from) / 60_000))
  if (minutes < 60) return `${minutes} min ago`
  const hours = Math.round(minutes / 60)
  return hours < 48 ? `${hours} h ago` : `${Math.round(hours / 24)} days ago`
}

// How often something can be done, such as "every 47 hours".
export function formatEvery(minutes: number): string {
  if (minutes === 60) return 'every hour'
  return minutes % 60 === 0 ? `every ${minutes / 60} hours` : `every ${minutes} minutes`
}

export function capitalize(text: string): string {
  return text.charAt(0).toUpperCase() + text.slice(1)
}
