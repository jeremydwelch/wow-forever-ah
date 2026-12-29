// Made-up data, used until the API exists.
import type { HistoryPoint, House, ItemDetail, ItemSummary, LadderStep, Variant } from './types'

const HOUR = 3_600_000
const HISTORY_DAYS = 29

export const houses: House[] = [
  { id: 111, faction: 'Alliance', ruleset: 'Normal' },
  { id: 114, faction: 'Horde', ruleset: 'Normal' },
  { id: 117, faction: 'Blackwater', ruleset: 'Normal' },
  { id: 110, faction: 'Alliance', ruleset: null },
  { id: 113, faction: 'Horde', ruleset: null },
]

interface Seed {
  id: number
  name: string
  quality: string
  itemClass: string
  level: number
  price: number
  units: number
  variants?: string[] // gear only
}

const seeds: Seed[] = [
  { id: 2589, name: 'Linen Cloth', quality: 'COMMON', itemClass: 'Trade Goods', level: 5, price: 85, units: 41200 },
  { id: 2592, name: 'Wool Cloth', quality: 'COMMON', itemClass: 'Trade Goods', level: 15, price: 310, units: 18400 },
  { id: 4306, name: 'Silk Cloth', quality: 'COMMON', itemClass: 'Trade Goods', level: 25, price: 540, units: 23900 },
  { id: 4338, name: 'Mageweave Cloth', quality: 'COMMON', itemClass: 'Trade Goods', level: 40, price: 1150, units: 9600 },
  { id: 14047, name: 'Runecloth', quality: 'COMMON', itemClass: 'Trade Goods', level: 50, price: 1980, units: 15100 },
  { id: 2770, name: 'Copper Ore', quality: 'COMMON', itemClass: 'Trade Goods', level: 10, price: 190, units: 12700 },
  { id: 2840, name: 'Copper Bar', quality: 'COMMON', itemClass: 'Trade Goods', level: 10, price: 235, units: 8900 },
  { id: 765, name: 'Silverleaf', quality: 'COMMON', itemClass: 'Trade Goods', level: 5, price: 120, units: 7300 },
  { id: 118, name: 'Minor Healing Potion', quality: 'COMMON', itemClass: 'Consumable', level: 5, price: 160, units: 940 },
  { id: 10256, name: "Adventurer's Bracers", quality: 'UNCOMMON', itemClass: 'Armor', level: 62, price: 24500, units: 11, variants: ['12728', '12734', ''] },
  { id: 2098, name: 'Double-Barreled Shotgun', quality: 'RARE', itemClass: 'Weapon', level: 26, price: 182500, units: 3, variants: [''] },
]

// A repeatable random number from 0 to 1.
function noise(seed: number): number {
  const x = Math.sin(seed * 12.9898) * 43758.5453
  return x - Math.floor(x)
}

function priceAt(seed: Seed, salt: number, hour: number): number {
  const wave = Math.sin(hour / 60 + salt) * 0.16 + Math.sin((hour / 24) * 2 * Math.PI) * 0.05 + Math.sin((hour / 168) * 2 * Math.PI) * 0.08
  const jitter = (noise(salt + Math.floor(hour / 5)) - 0.5) * 0.12
  return Math.max(1, Math.round(seed.price * (1 + wave + jitter)))
}

function unitsAt(seed: Seed, salt: number, hour: number): number {
  return Math.round(seed.units * (1 + Math.sin(hour / 45 + salt * 2) * 0.3 + (noise(hour + salt) - 0.5) * 0.06))
}

function lastHour(): number {
  return Math.floor(Date.now() / HOUR) * HOUR
}

function localDay(time: number): string {
  const d = new Date(time)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}

function history(seed: Seed, salt: number): HistoryPoint[] {
  const step = seed.variants ? 24 : 1
  const points: HistoryPoint[] = []
  for (let ago = HISTORY_DAYS * 24; ago >= step; ago -= step) {
    const hour = HISTORY_DAYS * 24 - ago
    if (!seed.variants && hour > 400 && hour < 412) continue // a scraper outage
    const time = lastHour() - ago * HOUR
    points.push({
      at: seed.variants ? localDay(time) : new Date(time).toISOString(),
      low: priceAt(seed, salt, hour),
      units: unitsAt(seed, salt, hour),
    })
  }
  return points
}

function ladder(low: number, units: number): LadderStep[] {
  const steps: LadderStep[] = []
  let left = units
  for (let i = 0; i < 12 && left > 0; i++) {
    const take = i === 11 ? left : Math.min(left, Math.ceil(units * (0.02 + noise(low + i) * 0.14)))
    steps.push({ price: Math.round(low * (1 + i * 0.04)), units: take })
    left -= take
  }
  return steps
}

function variant(seed: Seed, key: string, salt: number): Variant {
  const now = HISTORY_DAYS * 24
  const low = priceAt(seed, salt, now)
  const units = unitsAt(seed, salt, now)
  return {
    key,
    low,
    median: Math.round(low * 1.35),
    units,
    listings: Math.ceil(units / (seed.variants ? 1 : 14)),
    ladder: ladder(low, units),
    history: history(seed, salt),
  }
}

export function item(houseId: number, itemId: number): ItemDetail | null {
  const seed = seeds.find((s) => s.id === itemId)
  if (!seed) return null
  const variants = (seed.variants ?? ['']).map((key, i) => variant(seed, key, houseId + itemId + i * 7))
  return {
    id: seed.id,
    name: seed.name,
    quality: seed.quality,
    iconUrl: null,
    itemClass: seed.itemClass,
    itemLevel: seed.level,
    requiredLevel: seed.variants ? Math.max(1, seed.level - 5) : 0,
    updatedAt: new Date(lastHour()).toISOString(),
    historyStep: seed.variants ? 'day' : 'hour',
    variants: variants.sort((a, b) => (a.low ?? Infinity) - (b.low ?? Infinity)),
  }
}

function summary(houseId: number, seed: Seed): ItemSummary {
  const salt = houseId + seed.id
  const trend = Array.from({ length: HISTORY_DAYS }, (_, day) => priceAt(seed, salt, day * 24))
  const now = variant(seed, '', salt)
  return { id: seed.id, name: seed.name, quality: seed.quality, iconUrl: null, low: now.low, units: now.units, trend }
}

export function search(houseId: number, text: string): ItemSummary[] {
  const wanted = text.toLowerCase()
  return seeds.filter((s) => s.name.toLowerCase().includes(wanted)).map((s) => summary(houseId, s))
}
