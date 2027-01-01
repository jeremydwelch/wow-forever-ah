// Prices are 25 to 90 minutes old when all is well: houses update hourly, and
// collecting and analyzing them takes about 25 minutes.
const LATE = 2 * 60 * 60_000

export function isLate(updatedAt: number, now: number): boolean {
  return now - updatedAt > LATE
}
