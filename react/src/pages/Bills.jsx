import { useState } from 'react'
import { api, formatRupiah, fromIDR, moneyCurrency, todayISO } from '../api'
import { useApi } from '../useApi'
import { useAuth, canManage } from '../AuthContext.jsx'
import { useToast, useHiddenIds } from '../Toast.jsx'
import PageHeader from '../PageHeader.jsx'
import Modal from '../Modal.jsx'
import MoneyInput from '../MoneyInput.jsx'
import { SkeletonCard } from '../Skeleton.jsx'
import { IconPlus, IconClose, IconEdit } from '../icons.jsx'

const KINDS = { bill: 'Bill', debt: 'Debt', loan: 'Owed to you' }

const prettyDate = iso => new Date(`${iso}T12:00:00Z`).toLocaleDateString([], { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' })

function BillModal({ bill, onClose, onSaved }) {
  const [form, setForm] = useState({
    name: bill?.name || '', kind: bill?.kind || 'bill', amount: bill ? fromIDR(bill.amount) : '',
    due_date: bill?.due_date || '', repeat_monthly: !!bill?.repeat_monthly, note: bill?.note || '',
  })
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const set = (k, v) => setForm(f => ({ ...f, [k]: v }))

  async function submit(e) {
    e.preventDefault()
    setError('')
    if (!(Number(form.amount) > 0)) { setError('Enter an amount above zero.'); return }
    if (form.repeat_monthly && !form.due_date) { setError('A monthly bill needs a due date.'); return }
    const payload = { ...form, amount: Number(form.amount), ...moneyCurrency() }
    if (bill && payload.amount === fromIDR(bill.amount)) delete payload.amount
    setBusy(true)
    try {
      if (bill) await api.updateBill(bill.id, payload)
      else await api.addBill(payload)
      onSaved()
    } catch (err) { setError(err.message); setBusy(false) }
  }

  return (
    <Modal title={bill ? `Edit ${bill.name}` : 'Add bill or debt'} onClose={onClose}>
      <form className="family-form" onSubmit={submit}>
        {error && <div className="error-box" role="alert">{error}</div>}
        <label>Name
          <input data-autofocus value={form.name} onChange={e => set('name', e.target.value)} required maxLength={200} placeholder="e.g. Electricity" />
        </label>
        <label>Type
          <select value={form.kind} onChange={e => set('kind', e.target.value)}>
            <option value="bill">Bill to pay</option>
            <option value="debt">Debt to pay back</option>
            <option value="loan">Money owed to you</option>
          </select>
        </label>
        <label>Amount<MoneyInput value={form.amount} onChange={v => set('amount', v)} placeholder="e.g. 450k" required /></label>
        <label>Due date (optional)<input type="date" value={form.due_date} onChange={e => set('due_date', e.target.value)} /></label>
        <label className="checkbox-label">
          <input type="checkbox" checked={form.repeat_monthly} onChange={e => set('repeat_monthly', e.target.checked)} /> Repeats every month
        </label>
        <label>Note (optional)<input value={form.note} onChange={e => set('note', e.target.value)} maxLength={1000} /></label>
        <div className="family-form-actions">
          <button type="button" className="secondary" onClick={onClose}>Cancel</button>
          <button type="submit" disabled={busy}>{busy ? 'Saving...' : bill ? 'Save' : 'Add'}</button>
        </div>
      </form>
    </Modal>
  )
}

function PayModal({ bill, onClose, onSaved }) {
  const left = fromIDR(bill.remaining)
  const [amount, setAmount] = useState(left)
  const [paidOn, setPaidOn] = useState(todayISO)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const loan = bill.kind === 'loan'

  async function submit(e) {
    e.preventDefault()
    setError('')
    if (!(Number(amount) > 0)) { setError('Enter an amount above zero.'); return }
    setBusy(true)
    try {
      // leaving the amount out pays exactly what is left
      await api.payBill(bill.id, { paid_on: paidOn, ...(Number(amount) === left ? {} : { amount: Number(amount), ...moneyCurrency() }) })
      onSaved()
    } catch (err) { setError(err.message); setBusy(false) }
  }

  return (
    <Modal title={loan ? `Money received: ${bill.name}` : `Pay ${bill.name}`} onClose={onClose}>
      <form className="family-form" onSubmit={submit}>
        {error && <div className="error-box" role="alert">{error}</div>}
        <p className="muted">{formatRupiah(bill.remaining)} left. This records the payment here only; it does not add a spending entry.</p>
        <label>Amount<MoneyInput data-autofocus value={amount} onChange={setAmount} required /></label>
        <label>Date<input type="date" value={paidOn} onChange={e => setPaidOn(e.target.value)} required /></label>
        <div className="family-form-actions">
          <button type="button" className="secondary" onClick={onClose}>Cancel</button>
          <button type="submit" disabled={busy}>{busy ? 'Saving...' : 'Record payment'}</button>
        </div>
      </form>
    </Modal>
  )
}

function HistoryModal({ bill, manager, onClose, onChanged }) {
  const res = useApi(() => api.billPayments(bill.id), [bill.id])
  const toast = useToast()

  async function undo(p) {
    try {
      await api.undoBillPayment(bill.id, p.id)
      res.reload()
      onChanged()
    } catch (e) { toast.error(e.message) }
  }

  return (
    <Modal title={`Payments: ${bill.name}`} onClose={onClose}>
      {res.error && <div className="error-box" role="alert">{res.error}</div>}
      {!res.data && !res.error && <p className="muted">Loading...</p>}
      {res.data?.length === 0 && <p className="muted">No payments yet.</p>}
      <ul className="bill-history">
        {res.data?.map((p, i) => (
          <li key={p.id}>
            <span>{prettyDate(p.paid_on.slice(0, 10))} · {formatRupiah(p.amount)}{p.member_name && <span className="muted"> · {p.member_name}</span>}</span>
            {manager && i === 0 && <button className="secondary small" onClick={() => undo(p)}>Undo</button>}
          </li>
        ))}
      </ul>
    </Modal>
  )
}

export default function Bills() {
  const { user } = useAuth()
  const manager = canManage(user)
  const res = useApi(() => api.bills(), [])
  const toast = useToast()
  const [hidden, hide, unhide] = useHiddenIds()
  const [modal, setModal] = useState(null) // { type: 'edit' | 'pay' | 'history', bill }
  const bills = (res.data || []).filter(b => !hidden.has(b.id))
  const owe = bills.filter(b => b.kind !== 'loan').reduce((s, b) => s + b.remaining, 0)
  const owed = bills.filter(b => b.kind === 'loan').reduce((s, b) => s + b.remaining, 0)
  const saved = () => { setModal(null); res.reload() }

  function remove(b) {
    hide(b.id)
    toast.undoable({
      message: `Deleted "${b.name}" and its payments`,
      commit: () => api.deleteBill(b.id),
      onUndo: () => unhide(b.id),
      onCommitted: res.reload,
    })
  }

  return (
    <div>
      <PageHeader
        title="Bills and debts"
        subtitle={bills.length ? `${formatRupiah(owe)} to pay · ${formatRupiah(owed)} owed to you` : 'What is due, and who owes whom.'}
        actions={manager && <button onClick={() => setModal({ type: 'edit' })}><IconPlus width={14} height={14} aria-hidden="true" /> Add</button>}
      />
      {res.error && <div className="error-box" role="alert">{res.error} <button className="secondary" onClick={res.reload}>Try again</button></div>}
      {!res.data && !res.error && <SkeletonCard lines={4} />}
      {res.data && bills.length === 0 && (
        <div className="card empty-hint">
          <p>No bills or debts yet.</p>
          <p className="muted">{manager ? 'Add rent, electricity or money you lent, and it shows up on Today a week before it is due.' : 'The family admin or a parent can add them.'}</p>
          {manager && <button onClick={() => setModal({ type: 'edit' })}>Add a bill</button>}
        </div>
      )}
      {bills.length > 0 && (
        <ul className="card bill-list">
          {bills.map(b => (
            <li key={b.id} className={b.paid ? 'paid' : ''}>
              <div className="bill-main">
                <strong>{b.name}</strong>
                <span className="muted">
                  {KINDS[b.kind]}
                  {b.due_date && <> · <span className={b.overdue ? 'text-negative' : ''}>{b.overdue ? 'Overdue since' : 'Due'} {prettyDate(b.due_date)}</span></>}
                  {b.repeat_monthly && ' · monthly'}
                  {b.note && ` · ${b.note}`}
                </span>
              </div>
              <div className="bill-amount">
                <strong>{b.paid ? 'Paid' : formatRupiah(b.remaining)}</strong>
                {(b.paid || b.paid_amount > 0) && <span className="muted">of {formatRupiah(b.amount)}</span>}
              </div>
              <div className="bill-actions">
                {manager && !b.paid && <button className="small" onClick={() => setModal({ type: 'pay', bill: b })}>{b.kind === 'loan' ? 'Received' : 'Pay'}</button>}
                <button className="secondary small" onClick={() => setModal({ type: 'history', bill: b })} aria-label={`Payments for ${b.name}`}>History</button>
                {manager && <button className="icon-btn" onClick={() => setModal({ type: 'edit', bill: b })} aria-label={`Edit ${b.name}`} title="Edit"><IconEdit width={16} height={16} /></button>}
                {manager && <button className="icon-btn danger" onClick={() => remove(b)} aria-label={`Delete ${b.name}`} title="Delete"><IconClose width={14} height={14} /></button>}
              </div>
            </li>
          ))}
        </ul>
      )}
      {modal?.type === 'edit' && <BillModal bill={modal.bill} onClose={() => setModal(null)} onSaved={saved} />}
      {modal?.type === 'pay' && <PayModal bill={modal.bill} onClose={() => setModal(null)} onSaved={saved} />}
      {modal?.type === 'history' && <HistoryModal bill={modal.bill} manager={manager} onClose={() => setModal(null)} onChanged={res.reload} />}
    </div>
  )
}
