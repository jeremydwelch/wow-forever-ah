# Web (`web/`, React + Vite + TypeScript)

Not built yet. Recommended stack, chosen for someone new to frontend work: lots of documentation, few moving parts.
- **React Router** for pages, **TanStack Query** for data fetching and caching, **TanStack Table** for sortable/filterable deal tables.
- **Tailwind CSS + shadcn/ui** for decent-looking components without writing much CSS.
- **Apache ECharts** (`echarts-for-react`) for price/quantity history, zoomable over time.
- Pages: house picker (remembered in localStorage) → **Item search + item detail** (price/qty charts, current listing depth, market value with explanation) → **Deals** (filters: min profit, confidence, capital, item class) → **Crafting** (by profession, with cost breakdown) → **Status** (freshness per house) → **Admin** (token login, commands, settings, house labels).
- Dev: `npm run dev` (Vite dev server, proxies `/api` to the Go API in compose). Prod: `npm run build` → static files deployed to Firebase Hosting, which also forwards `/api/*` to the Cloud Run API.
