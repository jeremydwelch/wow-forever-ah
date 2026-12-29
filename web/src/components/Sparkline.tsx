import { sparklinePath } from '../lib/series'

const WIDTH = 160
const HEIGHT = 32
const PAD = 3 // room for the line's own thickness

// A small price graph without axes: it shows the shape, the page shows the numbers.
export function Sparkline({ values, label }: { values: (number | null)[]; label: string }) {
  const path = sparklinePath(values, WIDTH - 2 * PAD, HEIGHT - 2 * PAD)
  if (!path) return <span className="sparkline note">Not enough history</span>
  return (
    <svg className="sparkline" viewBox={`${-PAD} ${-PAD} ${WIDTH} ${HEIGHT}`} preserveAspectRatio="xMinYMid" role="img" aria-label={label}>
      <path d={path} />
    </svg>
  )
}
