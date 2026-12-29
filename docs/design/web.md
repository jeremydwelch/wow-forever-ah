# Web (`web/`, React + Vite + TypeScript)

The MVP has two screens, on made-up sample data until the API exists:

| Address | Shows |
|---|---|
| `/houses/{houseId}?search=` | Matching items with lowest price, units and a small price graph |
| `/houses/{houseId}/items/{itemId}` | Current prices, units at each price, price and units over time (hourly for commodities, daily for gear), and the average price by weekday |

`/` opens the last house used, kept in localStorage. The first time it's 114.

- **React Router** picks the screen from the address. **TanStack Query** fetches data and
  remembers it for 5 minutes. **ECharts** draws the item page's chart and loads only there,
  because it's most of the download. The small graphs are plain SVG.
- **Plain CSS** in one file, light and dark.
- All requests are in `src/api/client.ts`, and the shapes they return in `src/api/types.ts`.
- **Later:** deals, crafting (by profession, with cost breakdown), status (freshness per
  house), admin (token login, commands, settings, house labels).
- **Production:** `npm run build` makes static files for Firebase Hosting, which also
  forwards `/api/*` to the Cloud Run API.
