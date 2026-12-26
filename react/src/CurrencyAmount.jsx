import MoneyInput from './MoneyInput.jsx'
import { currencyOptions, formatOriginal, getCurrency } from './api'
import { parseLooseAmount } from './receiptOcr.js'

export const IDR = 'IDR'

/** The household currency (AuthContext user), used as the default for new entries. */
export function householdCurrency(user) {
  return user?.currency || getCurrency() || IDR
}

export const isForeign = row => !!row?.currency && row.currency !== IDR

/** "$12.50" for a row logged in a foreign currency, otherwise null. */
export function originalLabel(row) {
  // in the household currency the main figure already says it
  return isForeign(row) && row.currency !== getCurrency() && row.original_amount != null ? formatOriginal(row.original_amount, row.currency) : null
}

/** Form fields for editing a row: foreign rows prefill their original amount, older rows stay raw IDR. */
export function editFields(row) {
  return isForeign(row)
    ? { currency: row.currency, amount: String(row.original_amount ?? '') }
    : { currency: IDR, amount: row.amount }
}

// "12,50", "1,000", "1.234,56" and "1,234.50" read as expected (same rules as the CSV importer).
function parseDecimal(raw) {
  const t = String(raw).trim()
  return /^[\d.,\s]+$/.test(t) ? parseLooseAmount(t) : NaN
}

/** Amount to send: a whole number for IDR, up to 2 decimals for a foreign currency. */
export function toAmount(raw, currency) {
  if (!isForeign({ currency })) return Number(raw)
  return Math.round(parseDecimal(raw) * 100) / 100
}

/** True when the amount field holds a usable value for its currency. */
export function hasAmount(raw, currency) {
  return isForeign({ currency }) ? toAmount(raw, currency) > 0 : raw !== '' && raw !== null && raw !== undefined
}

/** Compact currency code picker, placed beside an amount input. */
export function CurrencySelect({ value, onChange, ...props }) {
  return (
    <select className="currency-select" value={value} onChange={e => onChange(e.target.value)} {...props}>
      {currencyOptions().map(c => <option key={c} value={c}>{c}</option>)}
    </select>
  )
}

/**
 * Currency select plus amount. IDR uses MoneyInput (thousands and shorthand like 25k).
 * A foreign currency uses a plain decimal field. onChange receives a patch: { currency } and/or { amount }.
 */
export function AmountField({ currency, amount, onChange, ...inputProps }) {
  const foreign = isForeign({ currency })

  function pickCurrency(code) {
    let next = amount
    if (amount !== '' && amount !== null && amount !== undefined) {
      next = code === IDR ? Math.round(parseDecimal(amount)) || '' : String(amount)
    }
    onChange({ currency: code, amount: next })
  }

  return (
    <span className="amount-field">
      <CurrencySelect value={currency} onChange={pickCurrency} aria-label="Currency" />
      {foreign ? (
        <input type="text" inputMode="decimal" autoComplete="off" value={amount}
          onChange={e => onChange({ amount: e.target.value })} {...inputProps} />
      ) : (
        <MoneyInput idr value={amount} onChange={v => onChange({ amount: v })} {...inputProps} />
      )}
    </span>
  )
}
