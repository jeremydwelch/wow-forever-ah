import type { HistoryPoint } from '../api/types'

const HOUR = 3_600_000
const DAY = 24 * HOUR

export interface Point {
  time: number
  low: number | null
  units: number | null // null = no data, which isn't the same as none listed
}

// "2026-12-29" alone would be read as UTC, which is the day before in the US.
export function parseAt(at: string): number {
  return new Date(at.length === 10 ? `${at}T00:00:00` : at).getTime()
}

// The last `days` days as chart points. A hole in the data gets an empty point,
// so the line breaks there instead of joining across it.
export function toPoints(history: HistoryPoint[], step: 'hour' | 'day', days: number): Point[] {
  const size = step === 'hour' ? HOUR : DAY
  const all = history.map((p) => ({ time: parseAt(p.at), low: p.low, units: p.units }))
  const last = all.at(-1)
  if (!last) return []

  const points: Point[] = []
  for (const p of all.filter((p) => p.time > last.time - days * DAY)) {
    const before = points.at(-1)
    // 1.5, because updates drift by minutes and a day can have 25 hours.
    if (before && p.time - before.time > size * 1.5) {
      points.push({ time: before.time + size, low: null, units: null })
    }
    points.push(p)
  }
  return points
}

export interface WeekdayPrice {
  weekday: number // 0 = Sunday, as in Date
  average: number
  days: number // how many of this weekday it's based on
}

const mean = (values: number[]) => values.reduce((sum, v) => sum + v, 0) / values.length

function groupBy<T, K>(items: T[], key: (item: T) => K): Map<K, T[]> {
  const groups = new Map<K, T[]>()
  for (const item of items) groups.set(key(item), [...(groups.get(key(item)) ?? []), item])
  return groups
}

// The average lowest price for each weekday that has one, Monday first. Each
// day is averaged first, so a day with missing hours counts as much as a full one.
export function weekdayPrices(history: HistoryPoint[]): WeekdayPrice[] {
  const prices = history.flatMap((p) => (p.low === null ? [] : [{ date: new Date(parseAt(p.at)), low: p.low }]))
  const days = [...groupBy(prices, (p) => p.date.toDateString()).values()].map((day) => ({
    weekday: day[0]!.date.getDay(),
    low: mean(day.map((p) => p.low)),
  }))
  return [...groupBy(days, (d) => d.weekday)]
    .map(([weekday, group]) => ({ weekday, average: mean(group.map((d) => d.low)), days: group.length }))
    .sort((a, b) => ((a.weekday + 6) % 7) - ((b.weekday + 6) % 7))
}

// An SVG path for a small graph. Nulls break the line; a flat line sits in the middle.
export function sparklinePath(values: (number | null)[], width: number, height: number): string {
  const known = values.filter((v) => v !== null)
  if (known.length < 2) return ''
  const min = Math.min(...known)
  const range = Math.max(...known) - min
  let path = ''
  let pen = 'M'
  values.forEach((v, i) => {
    if (v === null) {
      pen = 'M'
      return
    }
    const x = (i / (values.length - 1)) * width
    const y = range === 0 ? height / 2 : height - ((v - min) / range) * height
    path += `${pen}${x.toFixed(1)} ${y.toFixed(1)}`
    pen = 'L'
  })
  return path
}
