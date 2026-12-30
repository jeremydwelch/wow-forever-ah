import { useQuery } from '@tanstack/react-query'
import { useEffect, useId, useLayoutEffect, useRef, useState, type ReactNode, type RefObject } from 'react'
import { Link, type LinkProps } from 'react-router'
import { getTooltip } from '../api/client'
import type { ItemBase, Tooltip } from '../api/types'
import { placeTop } from '../lib/place'
import { ItemName } from './ItemIcon'

function useTooltip(itemId: number): Tooltip | null | undefined {
  const { data } = useQuery({
    queryKey: ['tooltip', itemId],
    queryFn: ({ signal }) => getTooltip(itemId, signal),
    staleTime: Infinity, // changes only when the game is patched
  })
  return data?.lines.length ? data : null
}

// The tooltip as part of the page, for screens without a mouse.
export function ItemDetails({ item }: { item: ItemBase }) {
  const tooltip = useTooltip(item.id)
  return tooltip && <Lines item={item} tooltip={tooltip} />
}

function Lines({ item, tooltip }: { item: ItemBase; tooltip: Tooltip }) {
  return (
    <div className="tooltip">
      <strong>
        <ItemName item={item} />
      </strong>
      {tooltip.lines.map((line, i) => (
        <div key={i} className={line.style && `line-${line.style}`}>
          <span>{line.text}</span>
          {line.right && <span>{line.right}</span>}
        </div>
      ))}
      {tooltip.bonusStats && <div className="line-note">Some have random bonus stats, not shown here.</div>}
    </div>
  )
}

const HOVER_DELAY = 150 // ms, so moving the mouse down a list doesn't open every tooltip

// A link to an item that shows its tooltip on hover and keyboard focus.
export function ItemLink({ item, children, ...link }: LinkProps & { item: ItemBase; children: ReactNode }) {
  const [open, setOpen] = useState(false)
  const timer = useRef(0)
  const anchor = useRef<HTMLAnchorElement>(null)
  const id = useId()

  function close() {
    clearTimeout(timer.current)
    setOpen(false)
  }
  useEffect(() => () => clearTimeout(timer.current), [])

  return (
    <>
      <Link
        {...link}
        ref={anchor}
        aria-describedby={open ? id : undefined}
        onPointerEnter={(e) => {
          if (e.pointerType === 'mouse') timer.current = window.setTimeout(() => setOpen(true), HOVER_DELAY)
        }}
        onPointerLeave={close}
        onFocus={(e) => setOpen(e.currentTarget.matches(':focus-visible'))} // keyboard only, not taps
        onBlur={close}
        onKeyDown={(e) => e.key === 'Escape' && close()}
      >
        {children}
      </Link>
      {open && <Floating id={id} item={item} anchor={anchor} close={close} />}
    </>
  )
}

const ICON_SPACE = 64 // lines it up with the item's name

interface FloatingProps {
  id: string
  item: ItemBase
  anchor: RefObject<HTMLAnchorElement | null>
  close: () => void
}

function Floating({ id, item, anchor, close }: FloatingProps) {
  const tooltip = useTooltip(item.id)
  const box = useRef<HTMLDivElement>(null)

  // Placed after it's drawn, because that's when its height is known.
  useLayoutEffect(() => {
    if (!box.current || !anchor.current) return
    const row = anchor.current.getBoundingClientRect()
    box.current.style.left = `${row.left + ICON_SPACE}px`
    box.current.style.top = `${placeTop(row, box.current.offsetHeight, window.innerHeight)}px`
  }, [anchor, tooltip])

  // It's fixed to the window, so scrolling would leave it behind.
  useEffect(() => {
    window.addEventListener('scroll', close, { passive: true })
    return () => window.removeEventListener('scroll', close)
  })

  return (
    <div ref={box} id={id} role="tooltip" className="floating">
      {tooltip && <Lines item={item} tooltip={tooltip} />}
    </div>
  )
}
