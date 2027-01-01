// What the API returns. The same shapes are in internal/store (site.go, deals.go, flips.go, sitecrafts.go, sitesources.go). Prices are copper per unit. A price is null when
// nothing for sale has a buyout.

export interface House {
  id: number
  faction: string | null
  rulesetId: number | null // null unless in app.house_rulesets; the picker uses lib/house.ts
}

export interface HouseUpdate {
  id: number
  updatedAt: string
}

export interface ItemBase {
  id: number
  name: string
  quality: string // COMMON, UNCOMMON, RARE, ...
  iconUrl: string | null
}

export interface ItemSummary extends ItemBase {
  low: number | null
  units: number
  trend: (number | null)[] // lowest price each finished day, oldest first; null = none listed or no data
}

// What it sold for over the last 14 finished days. Sales are guesses from listings that went away.
export interface Worth {
  price: number | null // the middle price of the units sold; null = nothing sold
  sold: number // units
}

// Units over the finished days with data, of the last 7.
export interface Sales {
  days: number
  sold: number
  unknown: number // left, and may have sold
  added: number // newly listed
}

export interface LadderStep {
  price: number
  units: number
}

export interface HistoryPoint {
  at: string // a time for hourly history, YYYY-MM-DD for daily
  low: number | null
  units: number // 0 = none listed
}

export interface Variant {
  key: string // '' for an item without bonus stats
  low: number | null // now
  median: number | null
  worth: Worth | null // null = not worked out yet
  sales: Sales | null // null = not listed on those days
  units: number
  listings: number
  ladder: LadderStep[] // cheapest first
  history: HistoryPoint[] // oldest first; hours or days without data are left out
}

export interface ItemDetail extends ItemBase {
  itemClass: string
  itemLevel: number
  requiredLevel: number
  vendorPays: number // for one; 0 = vendors don't buy it
  usedIn: ItemBase[] // what recipes make from it; only for weapons and armor
  updatedAt: string
  historyStep: 'hour' | 'day' // commodities are hourly, gear is daily
  variants: Variant[] // cheapest first
}

export interface VendorDeals {
  updatedAt: string | null // null if there are no deals
  deals: VendorDeal[] // most profit first, at most 100
}

// Something to buy and sell to any vendor for more.
export interface VendorDeal extends ItemBase {
  variant: string // '' for no bonus stats
  vendorPrice: number // what a vendor pays for one
  low: number
  units: number // cheap enough to gain from
  cost: number // to buy all of those
  profit: number
}

export interface Flips {
  updatedAt: string | null // null if there are no flips
  flips: Flip[] // most profit first, at most 100
}

// An item's cheapest units, to buy and sell at auction again.
export interface Flip extends ItemBase {
  variant: string // '' for no bonus stats
  units: number // all of them sell in a day, we expect
  low: number // what the cheapest of them costs
  dearest: number // and the dearest
  cost: number // of all of them
  salePrice: number // for one, before the cut
  deposits: number // expected to be lost on listings that don't sell
  profit: number // after the cut and those deposits
}

export interface Profession {
  id: number
  name: string
  recipes: number // that make an item
}

export interface Crafts {
  updatedAt: string | null // null if there are no crafts
  crafts: Craft[] // most profit a day first, and those that may not sell in a day last; recipes without a known cost or sale price are left out
}

// What one seller can expect to sell of an item in a day.
export interface Demand {
  asking: boolean // nothing sold, so salePrice is only what sellers ask
  sells: number | null // units; 0 = maybe none, null = too few days to say, or sold to a vendor
  confidence: 'high' | 'medium' // in sells
  soldDays: number // days any sold for salePrice or more
  salesDays: number // out of this many
}

// A recipe and what it earns, without the deposit.
export interface Craft extends Demand {
  recipeId: number
  product: ItemBase
  makes: number // units one craft makes
  varies: boolean // makes is an average
  salePrice: number // expected per unit, before the auction house's cut
  cost: number // of one craft's reagents
  profit: number // on one craft; negative is a loss
  profitable: number // how many crafts in a row each earn something, up to 1000
  perDay: number | null // profit on what sells in a day, or less with a cooldown; null like sells
  reagents: CraftBuy[]
  // How long to wait between crafts. When shared, the other shared recipes have to wait too.
  cooldown: { minutes: number; shared: boolean } | null
  skill: Skill | null // null = not known
}

// What it takes to learn a recipe.
export interface Skill {
  level: number
  estimated: boolean // can be 25 off, or more
}

// One way to learn a recipe, as players recorded it. The last three are only set for a vendor.
export interface RecipeSource {
  kind: 'profession' | 'trainer' | 'vendor' | 'quest' | 'drop'
  faction?: Side // every vendor seen selling it is on this side
  limited?: boolean // every vendor seen has it in limited stock
  cost?: string // what it costs if not just money
  places?: Place[] // who or what to go to, by zone and then name
}

// A trainer, a vendor, a quest, or what drops a recipe: a mob, a boss, a chest or a container.
export interface Place {
  name: string
  zone?: string // where it was seen most; a dungeon for what's inside one
  faction?: Side // if known and not both
}

export type Side = 'Alliance' | 'Horde'

// The cheapest way to buy a reagent for one craft.
export interface CraftBuy extends ItemBase {
  units: number
  vendorUnits: number // how many of the units to buy from a vendor
  cost: number // of all the units; 0 if sold out
  soldOut?: boolean // can't be bought now
}

// How to get an item, other than buying it at auction.
export interface Sources {
  vendorPrice: number | null // for one; null = vendors don't sell it
  recipes: Source[] // cheapest per unit first
  unpriced: Source[] // more recipes, with a reagent that's sold out; their cost leaves it out
  drops: { from: Drop[]; more: number } // what it's looted from, the best and surest first; more = places left out
  teaches: Taught[] // the recipes it teaches; empty for most items
}

// A recipe that the item teaches.
export interface Taught extends Source {
  name: string // of the recipe
  product: ItemBase | null // null = it makes no item, such as an enchant, or one the site doesn't know
}

// Gathering is mining, herbs, skinning and fishing. Other is a chest, a container or something on the ground.
export type DropKind = 'gather' | 'mob' | 'other'

// Something an item was looted from, as players recorded it: a mob, a boss, a node, a chest, a container or fishing in a zone.
export interface Drop {
  name: string
  kind: DropKind
  zone?: string
  how?: string // for a mob, if not from its corpse: skinning, mining or pick pocket
  seen: number // loots that had the item
  looted: number // loots recorded; for a boss, kills
}

// A recipe that makes the item, and what one craft costs.
export interface Source {
  recipeId: number
  profession: string
  makes: number // units one craft makes
  varies: boolean // makes is an average
  cost: number // of one craft's reagents
  reagents: CraftBuy[]
  cooldown: { minutes: number; shared: boolean } | null
  skill: Skill | null // null = not known
  learnFrom: RecipeSource[] // empty = not known
  taughtBy: RecipeItem[] // the items that teach it; empty = none, or not in the catalog
}

// An item that teaches a recipe, such as a pattern.
export interface RecipeItem extends ItemBase {
  drops: Sources['drops']
}

// What to do with an item: sell it, or craft it into something else.
export interface Options {
  options: Option[] // what sells in a day first, then what may not, then losses; most earned first in each
  more: number // options left out because there are too many
  unpriced: number // more recipes that use the item, but can't be made or sold now
  reagents: UsefulReagent[] // what the recipes need besides the item and vendors don't sell, most used first
  inside: Inside | null // what opening it gives; null if it doesn't open, or nobody recorded it
}

// What opening a container gives, as players recorded it, and what that sells for now.
export interface Inside {
  opened: number // how many were opened; few says little
  coins: number // copper in an average one
  each: number // what an average one's contents sell for, coins included
  items: InsideItem[] // what adds the most to each first
  others: number // more kinds of item found, which the site doesn't know
}

export interface InsideItem extends ItemBase {
  seen: number // containers that had it
  units: number // how many of it in all
  each: number | null // what one sells for, after the auction house's cut; null = no price
  adds: number // what it adds to an average container; 0 with no price
  vendor: boolean // sold to a vendor, not at auction
  asking: boolean // none sold, so each is only what sellers ask
}

// A reagent the visitor may already have.
export interface UsefulReagent extends ItemBase {
  uses: number // how many options need it, if the visitor has none; one with 0 can still open up another
}

// One thing to do with an item, which itself counts as free.
export interface Option extends Demand {
  each: number // copper earned per unit of the item, to a hundredth; negative is a loss
  vendor: boolean // sold to a vendor, not at auction
  salePrice: number // per unit of what's sold, before the auction house's cut
  afterCut: number // salePrice less that cut; vendors take none
  crafts: CraftStep[] // in order; empty to sell the item itself
}

// One recipe of an option, for one craft.
export interface CraftStep {
  recipeId: number
  profession: string
  product: ItemBase
  uses: number // units of the item, or of the step before's product
  makes: number // units of the product
  varies: boolean // makes is an average
  others: OtherReagent[] // reagents besides that item
  cooldown: { minutes: number; shared: boolean } | null
  skill: Skill | null // null = not known
}

export interface OtherReagent extends CraftBuy {
  have: boolean // the visitor has it, so it costs nothing
}

export interface TooltipLine {
  text: string
  right?: string // at the right edge, such as a weapon's speed
  style?: 'effect' | 'flavor' | 'item' | 'note'
}

// What the game shows for an item, whatever the house.
export interface Tooltip {
  lines: TooltipLine[] // empty = no details
  bonusStats: boolean // some listed now have bonus stats, which the lines leave out
}
