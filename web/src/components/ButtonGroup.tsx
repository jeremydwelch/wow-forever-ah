interface Props<T> {
  label: string // read out by screen readers
  options: readonly { value: T; label: string }[]
  value: T | undefined
  onPick: (value: T) => void
}

// A row of joined buttons where one is pressed.
export function ButtonGroup<T extends string | number>({ label, options, value, onPick }: Props<T>) {
  return (
    <div className="group" role="group" aria-label={label}>
      {options.map((o) => (
        <button key={o.value} type="button" aria-pressed={o.value === value} onClick={() => onPick(o.value)}>
          {o.label}
        </button>
      ))}
    </div>
  )
}
