# web/

Design: [docs/design/web.md](../docs/design/web.md). Run `make web`; before a push,
`make verify-web`. Needs Node 22.12 or newer.

- `src/pages` has one file per screen, `src/components` shared parts, `src/lib` pure
  functions with tests, `src/api` requests and types. Routes are in `src/main.tsx`; there is
  no `App.tsx`. A new screen also needs a link in `src/components/Layout.tsx`.
- Show an item's name with `ItemName`, never as plain text: it adds the color and the tooltip.
- Prices are copper. Show them with `formatMoney`.
- `null` units means no data; 0 means none listed. Never show one as the other.
- Colors are variables at the top of `styles.css`, each with a light and a dark value.
- Versions are exact. TypeScript stays on 6.0 until `typescript-eslint` supports 7.
- No Blizzard trademarks in the site's name.
