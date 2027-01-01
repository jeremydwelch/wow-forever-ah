# Web (`web/`, React + Vite + TypeScript)

The screens:

| Address | Shows |
|---|---|
| `/houses/{houseId}?search=` | Matching items with lowest price, units and a small price graph |
| `/houses/{houseId}/items/{itemId}` | What it's worth, what to do with it (for a container, what's inside and, if players opened 20 or more, what that sells for), whether to buy, make or loot it, current prices, how many sell in a day and the days of supply, units at each price, what buying several costs and how many are for sale below your price, price and units over time (hourly for commodities, daily for gear), and the average price by weekday |
| `/houses/{houseId}/crafting?profession=` | A profession's recipes, most profit a day first, and [what may not sell in a day](analyzer.md#sales-a-day) in a group below. Each opens to show what every reagent costs and where to buy it. The item's name links to its page, which is the one place for where to learn a recipe and what drops an item |
| `/houses/{houseId}/flips` | What to buy at auction and sell there again, for 10 silver or more, most profit first ([rules](analyzer.md)) |
| `/houses/{houseId}/vendor` | Items listed for at least 5 copper less than a vendor pays, most profit first |
| `/houses/{houseId}/status` | How old every house's prices are, linked from the footer. Over 2 hours is marked late: between updates they get about 1.5 hours old |

The header has two rows of buttons, faction and ruleset, which together pick the house
(`src/lib/house.ts`). Hardcore's houses have been empty so far, so nothing is found there.

`/` opens the last house used, kept in localStorage. The first time it's 114.

- **React Router** picks the screen from the address. **TanStack Query** fetches data and
  remembers it for 5 minutes. **ECharts** draws the item page's chart and loads only there,
  because it's most of the download. The small graphs are plain SVG.
- **Item tooltips** come from our own API, so visitors load no third-party script. They
  are part of `ItemName`, so every item's name shows its tooltip on hover and keyboard focus.
  The item page also shows it in full, as phones have no hover.
  Random bonus stats aren't in the data, so the tooltip says when they are missing.
- **The item page has three templates:** gear (weapons and armor), recipe, and material for
  everything else, picked by the item's class (`src/lib/template.ts`). Each is a component in
  `src/components/ItemTemplates.tsx` that fills in `ItemMarket`, the prices, history and details they
  share. Gear shows what a vendor pays and what recipes need it, if any, instead of "What should I do with
  this item?". Its "How do I get it?" has only crafting and
  looting. Recipe shows what a vendor pays too, and what it makes with the cost of the reagents. Its "How do I
  get it?" has vendors, quests and drops (`src/components/RecipePage.tsx`). An item never listed in the house has
  the same page without prices and history. Material's "How do I get it?" lists gathering, mobs, and chests and containers apart,
  the one with the best drop first.
- **"How do I get it?"** lists each recipe with its reagents, where to learn it, and a link to the item that
  teaches it with what drops that item (`src/components/Sources.tsx`). Gear also lists recipes with a sold out
  reagent, without a total. An item that teaches a recipe is left out until the catalog has it, as its page wouldn't open.
- **"What should I do with this item?"** on the item page, for materials, recommends the option that earns
  the most for each one, of what sells in a day, and lists the rest (`src/components/WhatToDo.tsx`). The ticked
  reagents are in the address (`?have=`), so Back keeps them. Professions you turn off are
  kept in localStorage, for every item. The crafting page lists the rest first, and opens on the first of them.
  - Everything that can be made from the item is listed once, through any number of steps, by
    the way that earns the most.
  - Reagents are listed by how many options need them. Those in no option only show in a
    search: they rarely change anything.
  - An option with no sales in 14 days is grey, last in its group, and never recommended.
  - What [may not sell in a day](analyzer.md#sales-a-day) is in a group below. If one earns more than the
    recommended option, it's mentioned as "If you can wait".
  - It assumes you have enough of the item. Each option says how many it takes and what
    that earns, for the fewest crafts that leave nothing over.
  - Each step's reagents are priced for one craft. A ticked reagent counts as free even if
    selling it would earn more.
- **Plain CSS** in one file, light and dark.
- All requests are in `src/api/client.ts`, and the shapes they return in `src/api/types.ts`.
- **Later:** admin (token login, commands, settings, house labels).
- **Password page:** shown instead of any screen while the API answers 401.
- **Production:** the image holds the built files, and `cmd/api` serves them beside the API.
