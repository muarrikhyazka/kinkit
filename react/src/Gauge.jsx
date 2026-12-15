import { useEffect, useState } from 'react'
import './gauge.css'

// The arc spans a 200-unit wide viewBox. The stroke is 14% of that width, and the
// radius leaves room for the stroke so the outer edge stays inside the viewBox.
const CX = 100
const CY = 100
const R = 86
const ARC = `M ${CX - R} ${CY} A ${R} ${R} 0 0 1 ${CX + R} ${CY}`

const prefersReducedMotion = () =>
  typeof window !== 'undefined' && !!window.matchMedia?.('(prefers-reduced-motion: reduce)').matches

/**
 * Semicircle budget gauge: how much of the month's budget has been spent,
 * with the budgeted total, what is left (or over), and income received.
 * format: money formatter, e.g. formatRupiah from api.js.
 */
export default function BudgetGauge({ spent, budgeted, income, format }) {
  const hasBudget = budgeted > 0
  const pct = hasBudget ? (spent / budgeted) * 100 : null
  const fraction = hasBudget ? Math.min(1, spent / budgeted) : 0
  const tone = pct === null ? 'primary' : pct > 100 ? 'danger' : pct >= 80 ? 'warning' : 'primary'
  const left = budgeted - spent
  const over = left < 0
  const pctRounded = pct === null ? null : Math.round(pct)

  // The fill starts empty and sweeps to its value on the first frame.
  const [revealed, setRevealed] = useState(prefersReducedMotion)
  useEffect(() => {
    if (revealed) return undefined
    const id = requestAnimationFrame(() => setRevealed(true))
    return () => cancelAnimationFrame(id)
  }, [revealed])

  const altText = hasBudget
    ? `Spent ${format(spent)} of ${format(budgeted)} budget, ${pctRounded} percent`
    : `Spent ${format(spent)} this month, no budget set`

  return (
    <div className="budget-gauge">
      <div className="budget-gauge-dial">
        <svg viewBox="0 0 200 114" role="img" aria-label={altText}>
          <path d={ARC} pathLength="100" className="budget-gauge-track" />
          {fraction > 0 && (
            <path
              d={ARC}
              pathLength="100"
              className={`budget-gauge-fill is-${tone}`}
              strokeDasharray="100 100"
              style={{ strokeDashoffset: revealed ? 100 - fraction * 100 : 100 }}
            />
          )}
        </svg>
        <div className="budget-gauge-centre" aria-hidden="true">
          <span className="budget-gauge-caption">Spent this month</span>
          <span className="budget-gauge-amount">{format(spent)}</span>
          <span className="budget-gauge-note">{hasBudget ? `${pctRounded}% of budget` : 'No budget set'}</span>
        </div>
      </div>

      <dl className={`budget-gauge-stats${hasBudget ? '' : ' no-budget'}`}>
        {hasBudget && (
          <div>
            <dt>Budgeted</dt>
            <dd>{format(budgeted)}</dd>
          </div>
        )}
        {hasBudget && (
          <div>
            <dt>{over ? 'Over by' : 'Left'}</dt>
            <dd className={over ? 'is-over' : undefined}>{format(over ? -left : left)}</dd>
          </div>
        )}
        <div>
          <dt>Income received</dt>
          <dd>{format(income)}</dd>
        </div>
      </dl>
    </div>
  )
}
