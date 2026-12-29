import { expect, test } from 'vitest'
import { parseAt, sparklinePath, toPoints, weekdayPrices } from './series'

const at = (hour: number) => ({ at: new Date(Date.UTC(2026, 0, 1, hour)).toISOString(), low: hour, units: 1 })

test('a day is read as local midnight', () => {
  expect(new Date(parseAt('2026-12-29')).getDate()).toBe(29)
})

test('a hole in hourly data breaks the line', () => {
  expect(toPoints([at(0), at(1), at(5)], 'hour', 7).map((p) => p.low)).toEqual([0, 1, null, 5])
})

test('only the asked-for days are kept, counted back from the newest', () => {
  expect(toPoints([at(0), at(1), at(25)], 'hour', 1).map((p) => p.low)).toEqual([25])
})

test('no history gives no points', () => {
  expect(toPoints([], 'day', 7)).toEqual([])
})

test('sparkline scales to its box and breaks at nulls', () => {
  expect(sparklinePath([10, 20, null, 10, 15], 100, 10)).toBe('M0.0 10.0L25.0 0.0M75.0 10.0L100.0 5.0')
})

test('sparkline needs two prices, and centers a flat line', () => {
  expect(sparklinePath([5, null], 100, 10)).toBe('')
  expect(sparklinePath([5, 5], 100, 10)).toBe('M0.0 5.0L100.0 5.0')
})

test('weekday prices average each day, then the days, Monday first', () => {
  const point = (at: string, low: number | null) => ({ at, low, units: 1 })
  const history = [
    point('2026-12-20T10:00:00', 50), // Sunday
    point('2026-12-21T10:00:00', 100), // Monday, two hours
    point('2026-12-21T11:00:00', 200),
    point('2026-12-22', null), // Tuesday, no price
    point('2026-12-28', 250), // Monday
  ]
  expect(weekdayPrices(history)).toEqual([
    { weekday: 1, average: 200, days: 2 },
    { weekday: 0, average: 50, days: 1 },
  ])
})
