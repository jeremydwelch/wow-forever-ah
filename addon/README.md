# Forever Harvest

Our addon. It records what vendors sell, what profession trainers teach and what your
character loots, which Blizzard's API doesn't have ([why we want it](../docs/briefs.md#game-data-the-api-doesnt-have)).
It has no window and no settings.

**Tried in game** on 2027-01-01, client 1.60.1.71619: vendors, trainers, corpses, fishing and
disenchanting [record right](../docs/discovery.md#first-harvest-2027-01-01). Not tried yet:
skinning, mining, herbs, chests, clams and coins. A test also runs it against a stand-in for
the game (`internal/harvest`).

## Install

`WOW_DIR` is the game folder that holds `Interface` and `WTF`, such as
`World of Warcraft/_forever_`.

```sh
make addon WOW_DIR="/path/to/World of Warcraft/_forever_"
```

Then restart the game. The AddOns list on the character screen should show Forever
Harvest. Run the command again after pulling a newer version.

By hand, or on Windows without bash: copy the `addon/ForeverHarvest` folder into
`Interface/AddOns/`.

## While you play

- Open a vendor or a profession trainer. That records everything they list, and
  replaces what was recorded for them before.
- Loot as usual: corpses, skinning, mining, herbs, chests, clams and other containers,
  disenchanting and fishing. Each loot adds to a count for that mob, node, container,
  disenchanted item or fishing map.
- Type `/harvest` to see how many vendors, trainers and kinds of loot are recorded.
- At a trainer it turns on all three filters (available, unavailable, already known), so
  every recipe is listed.

## Harvest, after you play

1. Log out, or type `/reload`: the game only saves then.
2. Copy the saved file into the repo:
   ```sh
   make harvest WOW_DIR="/path/to/World of Warcraft/_forever_"
   ```
   By hand: copy `WTF/Account/<your account>/SavedVariables/ForeverHarvest.lua` to
   `addon/harvest/ForeverHarvest.lua`.
3. Commit and push `addon/harvest/ForeverHarvest.lua`, and tell Claude.

The saved file keeps everything from earlier sessions, so each harvest replaces the last.

## What the file holds

For each vendor or trainer, by its number in the game: its name, the zone and map the
character stood in, the client build, the character's faction and how the NPC regards it.
That doesn't tell whether the price is discounted: at 5, some vendors charge full price and
others 5% less. Then its rows:

- **Vendor:** item, price in copper, how many that buys, how many are left (-1 when it
  never runs out) and whether it costs more than money.
- **Trainer:** recipe name, spell, the profession and skill asked, the cost and the level.

For loot, by where it came from: how many times it was looted, the coins, and for each
item how often it was there and how many in all. A corpse has its name; all have the zone
and map of the last loot. The keys are [EG Link's](../docs/discovery.md#game-data-sources-2026-12-31),
such as `npc:3099` for a corpse and `npc:3099|spell:8613` for skinning it. Disenchanting
an item is `item:<its number>|spell:13262`.

Each loot also counts the spot where the character stood, as `map:x:y` with x and y in
hundredths of the map: next to the corpse, node or fishing water. Containers have no
spot, and the game gives none in a dungeon.

Left out of loot: quest items, and anything in a dungeon, where the game hides the corpse.
A corpse left half looted counts once, until you log out.

No character name, account name or time. The repo is public, so the file does show what
your character has been killing and gathering.

## Remove

```sh
WOW_DIR="/path/to/World of Warcraft/_forever_" scripts/addon.sh remove
```

Or delete `Interface/AddOns/ForeverHarvest`. What it saved stays in `WTF`.
