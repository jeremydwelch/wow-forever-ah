import { useQuery } from '@tanstack/react-query'
import { useEffect, useId, useLayoutEffect, useRef, useState, type RefObject } from 'react'
import { createPortal } from 'react-dom'
import { getTooltip } from '../api/client'
import type { ItemBase, Tooltip } from '../api/types'
import { placeLeft, placeTop } from '../lib/place'

// An item's name in its quality color, with its tooltip on hover and keyboard focus.
// Show every item with this, and the tooltip comes with it.
export function ItemName({ item }: { item: ItemBase }) {
  const name = useRef<HTMLSpanElement>(null)
  const open = useOpen(name)
  return (
    <>
      <span ref={name} className={qualityClass(item)}>
        {item.name}
      </span>
      {/* Drawn at the end of the page, so it isn't part of the link's text or style. */}
      {open && createPortal(<Floating item={item} name={name} />, document.body)}
    </>
  )
}

function qualityClass(item: ItemBase): string {
  return `quality-${item.quality.toLowerCase()}`
}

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
      <strong className={qualityClass(item)}>{item.name}</strong>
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

// What you point at to see the tooltip: the whole link or row the name is in, or just the name.
function hoverArea(name: Element): Element {
  return name.closest('a, button, summary') ?? name
}

// Whether to show the tooltip. The listeners are added by hand because the
// hover area belongs to whichever page shows the name.
function useOpen(name: RefObject<HTMLElement | null>): boolean {
  const [open, setOpen] = useState(false)

  useEffect(() => {
    if (!name.current) return
    const area = hoverArea(name.current)
    const listeners = new AbortController()
    let timer = 0

    function on<K extends keyof HTMLElementEventMap>(type: K, handle: (e: HTMLElementEventMap[K]) => void) {
      area.addEventListener(type, handle as EventListener, { signal: listeners.signal })
    }
    function close() {
      clearTimeout(timer)
      setOpen(false)
    }
    on('pointerenter', (e) => {
      if (e.pointerType === 'mouse') timer = window.setTimeout(() => setOpen(true), HOVER_DELAY)
    })
    on('pointerleave', close)
    on('focus', () => area.matches(':focus-visible') && setOpen(true)) // keyboard only, not taps
    on('blur', close)
    on('click', close) // it would cover what a row opens
    on('keydown', (e) => e.key === 'Escape' && close())
    return () => {
      clearTimeout(timer)
      listeners.abort()
    }
  }, [name])

  return open
}

function Floating({ item, name }: { item: ItemBase; name: RefObject<HTMLElement | null> }) {
  const tooltip = useTooltip(item.id)
  const box = useRef<HTMLDivElement>(null)
  const id = useId()

  // Screen readers read the tooltip after the link's text.
  useEffect(() => {
    if (!name.current) return
    const area = hoverArea(name.current)
    area.setAttribute('aria-describedby', id)
    return () => area.removeAttribute('aria-describedby')
  }, [name, id])

  // Placed after it's drawn, because that's when its size is known, and again
  // on scroll: tabbing to a link below the window scrolls to it.
  useLayoutEffect(() => {
    function place() {
      if (!box.current || !name.current) return
      const { left } = name.current.getBoundingClientRect()
      const area = hoverArea(name.current).getBoundingClientRect()
      box.current.style.left = `${placeLeft(left, box.current.offsetWidth, window.innerWidth)}px`
      box.current.style.top = `${placeTop(area, box.current.offsetHeight, window.innerHeight)}px`
    }
    place()
    window.addEventListener('scroll', place, { passive: true })
    return () => window.removeEventListener('scroll', place)
  }, [name, tooltip])

  return (
    <div ref={box} id={id} role="tooltip" className="floating">
      {tooltip && <Lines item={item} tooltip={tooltip} />}
    </div>
  )
}
