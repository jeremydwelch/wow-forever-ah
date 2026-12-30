const GAP = 4

// Where the top of a box goes: under its anchor, or above it if only that
// fits, or else as low as the window allows. All are pixels from the window's top.
export function placeTop(anchor: { top: number; bottom: number }, height: number, windowHeight: number): number {
  const below = anchor.bottom + GAP
  if (below + height <= windowHeight) return below
  const above = anchor.top - GAP - height
  if (above >= 0) return above
  return Math.max(0, windowHeight - height)
}
