import { useEffect, useState } from 'react'
import { api, formatRupiah, onSpendingChanged } from '../api'
import { useYearMonth } from '../YearContext.jsx'
import { useApi } from '../useApi'
import { categoryColor } from '../categoryColor'
import PieChart from '../PieChart.jsx'
import BarChart from '../BarChart.jsx'
import StatCard from '../StatCard.jsx'
import { SkeletonStats, SkeletonCard } from '../Skeleton.jsx'
import { ChevronLink } from '../ChevronLink.jsx'

const LIST_MAX = 500
const EVENT_KEY = 'kinkit_dashboard_event'

/** Dashboard tab: totals per event, or one event's breakdown. All time. */
export default function EventsTab() {
  const { valueMax } = useYearMonth()
  const [picked, setPicked] = useState(() => {
    try { return localStorage.getItem(EVENT_KEY) || '' } catch { return '' }
  })
  function pick(name) {
    setPicked(name)
    try { localStorage.setItem(EVENT_KEY, name) } catch { /* storage blocked */ }
  }

  const { data, error, reload } = useApi(
    () => Promise.all([
      api.reportEvents(picked, valueMax),
      picked ? api.spending(null, null, 1, LIST_MAX, { event: picked, valueMax }) : null,
    ]).then(([report, list]) => ({ report, list, event: picked })),
    [picked, valueMax],
  )
  useEffect(() => onSpendingChanged(reload), [reload])

  if (!data) {
    if (!error) return <><SkeletonStats count={3} /><SkeletonCard chart lines={1} /></>
    return (
      <div className="error-box" role="alert">
        <p>Could not load your events: {error}</p>
        <button className="secondary" onClick={reload}>Try again</button>
      </div>
    )
  }

  const { report, list } = data
  const events = report.events
  const current = events.find(e => e.name === data.event)

  if (events.length === 0) {
    return (
      <div className="card empty-hint">
        <p>No events yet. Type a name such as &ldquo;Bali trip&rdquo; in the Event field when you add or edit spending, and it appears here.</p>
        <ChevronLink to="/transactions/spending" className="standalone">Open Spending</ChevronLink>
      </div>
    )
  }

  return (
    <div>
      {error && <div className="error-box" role="alert">Could not load the latest figures: {error}</div>}
      <div className="card inline-form filters-bar">
        <label className="field-inline">
          <span className="muted">Event</span>
          <select value={current ? current.name : ''} onChange={e => pick(e.target.value)}>
            <option value="">All events</option>
            {events.map(e => <option key={e.name} value={e.name}>{e.name}</option>)}
          </select>
        </label>
      </div>

      {!current && (
        <div className="card">
          <h2>Total spent per event</h2>
          <BarChart
            labels={events.map(e => e.name)}
            datasets={[{ label: 'Total', data: events.map(e => e.total), color: 'var(--warning)' }]}
            highlight="max"
          />
          <div className="table-scroll">
            <table className="responsive-table">
              <thead><tr><th>Event</th><th>Dates</th><th className="num">Transactions</th><th className="num">Total</th></tr></thead>
              <tbody>
                {events.map(e => (
                  <tr key={e.name}>
                    <td data-label="Event"><button type="button" className="link-btn" onClick={() => pick(e.name)}>{e.name}</button></td>
                    <td data-label="Dates">{e.from === e.to ? e.from : `${e.from} to ${e.to}`}</td>
                    <td data-label="Transactions" className="num">{e.count}</td>
                    <td data-label="Total" className="num">{formatRupiah(e.total)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {current && (
        <>
          <div className="cards-row">
            <StatCard label="Total spent" value={formatRupiah(current.total)} tone="expense" />
            <StatCard label="Transactions" value={String(current.count)} />
            <StatCard label="Average per spending day" value={formatRupiah(report.by_date.length ? current.total / report.by_date.length : 0)}
              sub={current.from === current.to ? current.from : `${current.from} to ${current.to}`} />
          </div>
          <div className="grid-2">
            <div className="card">
              <h2>By category</h2>
              <PieChart data={report.by_category} />
            </div>
            <div className="card">
              <h2>By day</h2>
              <BarChart labels={report.by_date.map(d => d.date)} datasets={[{ label: 'Spent', data: report.by_date.map(d => d.total), color: 'var(--warning)' }]} />
            </div>
          </div>
          {list && (
            <div className="card table-scroll">
              <h2>Transactions</h2>
              {list.total > list.rows.length && <p className="muted">Showing the latest {list.rows.length} of {list.total}.</p>}
              <table className="responsive-table">
                <thead><tr><th>Date</th><th>Description</th><th>Category</th><th className="num">Amount</th></tr></thead>
                <tbody>
                  {list.rows.map(s => (
                    <tr key={s.id}>
                      <td data-label="Date">{s.tx_date}</td>
                      <td data-label="Description">{s.description}</td>
                      <td data-label="Category"><span className="tag" style={{ background: categoryColor(s.category_name) + '22', color: categoryColor(s.category_name) }}>{s.category_name || 'Other'}</span></td>
                      <td data-label="Amount" className="num">{formatRupiah(s.amount)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </>
      )}
    </div>
  )
}
