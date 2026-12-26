import { createContext, useContext, useState } from 'react'

const YearContext = createContext(null)

// The server buckets by the household time zone; this device's date is the closest match.
export function currentPeriod() {
  const now = new Date()
  return { year: now.getFullYear(), month: now.getMonth() + 1 }
}

export function YearProvider({ children }) {
  const [year, setYear] = useState(() => currentPeriod().year)
  const [month, setMonth] = useState(() => currentPeriod().month)
  const [valueMax, setValueMax] = useState('all') // 'all' | '10jt' | '100jt'
  return (
    <YearContext.Provider value={{ year, setYear, month, setMonth, valueMax, setValueMax }}>
      {children}
    </YearContext.Provider>
  )
}

export function useYearMonth() {
  return useContext(YearContext)
}
