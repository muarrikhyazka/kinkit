import { Chart as ChartJS, CategoryScale, LinearScale, BarElement, Tooltip, Legend } from 'chart.js'
import { color as chartColor } from 'chart.js/helpers'
import { Bar } from 'react-chartjs-2'
import { formatRupiah } from './api'

ChartJS.register(CategoryScale, LinearScale, BarElement, Tooltip, Legend)

const isDark = () => document.documentElement.getAttribute('data-theme') === 'dark'
const cssVar = (name) => getComputedStyle(document.documentElement).getPropertyValue(name).trim()
const resolveColor = (c) => (c.startsWith('var(') ? cssVar(c.slice(4, -1)) : c)

// Chart.js parses hex, rgb(a), hsl and named colours. Anything it cannot parse keeps its full colour.
const withAlpha = (c, a) => {
  try {
    return chartColor(c).alpha(a).rgbString() || c
  } catch {
    return c
  }
}

const maxIndex = (values) => {
  let idx = -1
  values.forEach((v, i) => {
    if (idx < 0 || v > values[idx]) idx = i
  })
  return idx >= 0 && values[idx] > 0 ? idx : null
}

/**
 * Vertical bar chart (grouped or single-series), built on Chart.js.
 * datasets: [{ label, data: number[], color }]
 * labels: string[] (x-axis categories)
 * highlight: 'max' (largest value of the first dataset) or a category index. The other bars fade to 30% alpha.
 */
export default function BarChart({ labels, datasets, height = 260, highlight }) {
  const textColor = isDark() ? '#e5e7eb' : '#1e2330'
  const gridColor = isDark() ? '#2c3350' : '#e5e7eb'

  const hi = highlight === 'max'
    ? maxIndex(datasets[0]?.data ?? [])
    : Number.isInteger(highlight) ? highlight : null
  // Fade only a single-series chart with a valid index; grouped charts keep full colours.
  const active = datasets.length === 1 && hi !== null && hi < datasets[0].data.length
  const pill = active
  const barColours = (d) => {
    const full = resolveColor(d.color)
    if (!active) return full
    const faded = withAlpha(full, 0.3)
    return d.data.map((_, i) => (i === hi ? full : faded))
  }

  const data = {
    labels,
    datasets: datasets.map(d => ({
      label: d.label,
      data: d.data,
      backgroundColor: barColours(d),
      borderRadius: pill ? 999 : { topLeft: 8, topRight: 8, bottomLeft: 0, bottomRight: 0 },
      maxBarThickness: 34,
    })),
  }

  const options = {
    responsive: true,
    maintainAspectRatio: false,
    interaction: { mode: 'nearest', axis: 'x', intersect: false },
    plugins: {
      legend: { display: datasets.length > 1, labels: { color: textColor, boxWidth: 10, font: { size: 11 } } },
      tooltip: {
        callbacks: {
          label: (ctx) => `${ctx.dataset.label}: ${formatRupiah(ctx.raw)}`,
        },
      },
      datalabels: { display: false },
    },
    scales: {
      x: { ticks: { color: textColor, font: { size: 11 } }, grid: { display: false } },
      y: { ticks: { color: textColor, font: { size: 10 }, callback: (v) => formatRupiah(v) }, grid: { color: gridColor } },
    },
  }

  return <div style={{ height }}><Bar data={data} options={options} /></div>
}
