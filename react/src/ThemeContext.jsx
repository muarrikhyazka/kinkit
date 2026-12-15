import { createContext, useContext, useEffect, useState } from 'react'

const ThemeContext = createContext(null)
const THEME_KEY = 'kinkit_theme'

// Ordered for the cycle button; label is what shows in the UI.
export const THEMES = [
  { id: 'light', label: 'Light' },
  { id: 'dark', label: 'Dark' },
  { id: 'playful', label: 'Playful (kids)' },
  { id: 'senior', label: 'Senior (high-contrast)' },
]

export function ThemeProvider({ children }) {
  const [theme, setTheme] = useState(() => localStorage.getItem(THEME_KEY) || 'light')

  useEffect(() => {
    document.documentElement.setAttribute('data-theme', theme)
    // The browser bar follows the in-app theme, not the OS setting. Only dark has a dark chrome.
    document.querySelector('meta[name="theme-color"]')?.setAttribute('content', theme === 'dark' ? '#151517' : '#ffffff')
    localStorage.setItem(THEME_KEY, theme)
  }, [theme])

  // The quick toggle only flips light <-> dark (same fonts and colors, white
  // swapped for black). Playful and Senior are picked in Settings > Display.
  function toggle() {
    setTheme(theme === 'dark' ? 'light' : 'dark')
  }

  return (
    <ThemeContext.Provider value={{ theme, setTheme, toggle }}>
      {children}
    </ThemeContext.Provider>
  )
}

export function useTheme() {
  return useContext(ThemeContext)
}
