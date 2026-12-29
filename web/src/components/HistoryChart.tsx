import { LineChart } from 'echarts/charts'
import { AxisPointerComponent, GridComponent, TooltipComponent } from 'echarts/components'
import * as echarts from 'echarts/core'
import { SVGRenderer } from 'echarts/renderers'
import { useEffect, useRef } from 'react'
import { formatCount, formatMoney, formatPoint } from '../lib/format'
import type { Point } from '../lib/series'

// Only the parts used here, to keep the download small.
echarts.use([LineChart, GridComponent, TooltipComponent, AxisPointerComponent, SVGRenderer])

interface Props {
  points: Point[]
  step: 'hour' | 'day'
}

// Price above, units for sale below. Two charts with one time axis, because a
// second scale on the same chart would suggest a link that isn't there.
export function HistoryChart({ points, step }: Props) {
  const box = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const element = box.current!
    const dark = window.matchMedia('(prefers-color-scheme: dark)')
    const chart = echarts.init(element, null, { renderer: 'svg' })
    const draw = () => chart.setOption(options(points, step, element), true)
    const resize = new ResizeObserver(() => chart.resize())

    draw()
    resize.observe(element)
    dark.addEventListener('change', draw)
    return () => {
      dark.removeEventListener('change', draw)
      resize.disconnect()
      chart.dispose()
    }
  }, [points, step])

  return <div className="chart" ref={box} role="img" aria-label="Lowest price and units for sale over time" />
}

// The color a CSS variable has right now, as rgb(). ECharts can't read
// light-dark(), and drops the line when it needs a hover shade of it.
function resolveColor(element: HTMLElement, name: string): string {
  const probe = document.createElement('span')
  probe.style.color = `var(${name})`
  element.append(probe)
  const { color } = getComputedStyle(probe)
  probe.remove()
  return color
}

function options(points: Point[], step: 'hour' | 'day', element: HTMLElement): echarts.EChartsCoreOption {
  const color = (name: string) => resolveColor(element, name)
  const ink = color('--ink')
  const muted = color('--muted')
  const rule = color('--rule')

  const timeAxis = { type: 'time', axisLine: { lineStyle: { color: rule } }, axisTick: { show: false } }
  const valueAxis = { type: 'value', splitNumber: 4, splitLine: { lineStyle: { color: rule } } }
  const labels = { color: muted, fontSize: 13, hideOverlap: true }
  const line = {
    type: 'line',
    showSymbol: points.length < 15, // few points: show each one
    symbol: 'circle',
    symbolSize: 8,
    lineStyle: { width: 2 },
  }

  // Without 'none', ECharts narrows one chart to fit its labels and the times no longer line up.
  const sides = { left: 78, right: 24, outerBoundsMode: 'none' }

  return {
    animation: false,
    textStyle: { fontFamily: getComputedStyle(element).fontFamily },
    axisPointer: { link: [{ xAxisIndex: 'all' }], lineStyle: { color: muted } },
    grid: [
      { ...sides, top: 12, height: 210 },
      { ...sides, top: 280, height: 90 },
    ],
    xAxis: [
      { ...timeAxis, gridIndex: 0, axisLabel: { show: false } },
      { ...timeAxis, gridIndex: 1, axisLabel: { ...labels, formatter: { day: '{MMM} {d}' } } },
    ],
    yAxis: [
      // Prices don't start at 0, so small moves can be seen. Units do.
      { ...valueAxis, gridIndex: 0, scale: true, axisLabel: { ...labels, formatter: (v: number) => formatMoney(Math.round(v)) } },
      { ...valueAxis, gridIndex: 1, splitNumber: 2, axisLabel: { ...labels, formatter: formatCount } },
    ],
    tooltip: {
      trigger: 'axis',
      backgroundColor: color('--ground'),
      borderColor: rule,
      textStyle: { color: ink },
      formatter: (hits: { dataIndex: number }[]) => tooltip(points[hits[0]?.dataIndex ?? -1], step),
    },
    series: [
      { ...line, color: color('--price-line'), data: points.map((p) => [p.time, p.low]) },
      { ...line, color: color('--units-line'), xAxisIndex: 1, yAxisIndex: 1, data: points.map((p) => [p.time, p.units]) },
    ],
  }
}

// Only numbers and dates go in, so nothing needs escaping.
function tooltip(point: Point | undefined, step: 'hour' | 'day'): string {
  if (!point || point.units === null) return 'No data'
  const price = point.low === null ? 'No buyout' : formatMoney(point.low)
  return `${formatPoint(point.time, step)}<br><strong>${price}</strong><br>${formatCount(point.units)} for sale`
}
