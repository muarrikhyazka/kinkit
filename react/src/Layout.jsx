import { useEffect, useState } from 'react'
import { Link, NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom'
import { useAuth, canLogSpending, canManage } from './AuthContext.jsx'
import { useOffline } from './OfflineContext.jsx'
import { useTheme, THEMES } from './ThemeContext.jsx'
import { formatRupiah, formatOriginal, onSpendingChanged } from './api'
import { navRoutes, routeTo, routeEnd } from './routes.jsx'
import QuickAddSpending from './QuickAddSpending.jsx'
import GamificationBadge from './GamificationBadge.jsx'
import Modal from './Modal.jsx'
import OnboardingChecklist from './OnboardingChecklist.jsx'
import { IconLogout, IconCollapse, IconExpand, IconMenu, IconSun, IconMoon, IconPlus, IconMore, IconClose, IconGuide, IconChevronRight, IconChevronDown, IconMap, KinkitLogo } from './icons.jsx'
import { useNavMode, readNavMode } from './game/navMode.js'
import { moduleOn } from './modules.js'
import './game/game-shell.css'

const COLLAPSE_KEY = 'kinkit_sidebar_collapsed'
const HIDDEN_KEY = 'kinkit_sidebar_hidden'
const GROUPS_KEY = 'kinkit_sidebar_groups_closed'
const WORLD_SEEN_KEY = 'kinkit_world_seen'
let worldSeen = false // fallback when sessionStorage is blocked

// True once per browser session: game mode opens on the town map the first time.
function takeFirstWorldVisit() {
  let seen = worldSeen
  try { seen = seen || sessionStorage.getItem(WORLD_SEEN_KEY) === '1' } catch { /* ignore */ }
  if (seen) return false
  worldSeen = true
  try { sessionStorage.setItem(WORLD_SEEN_KEY, '1') } catch { /* ignore */ }
  return true
}

function ConnStatus({ serverOnline, queueSize, compact }) {
  const text = serverOnline ? 'Online' : `Offline${queueSize ? ` (${queueSize})` : ''}`
  return (
    <div
      className={`conn-status ${serverOnline ? 'online' : 'offline'}`}
      title={serverOnline ? 'Connected to server' : `Offline${queueSize ? `: ${queueSize} transaction(s) waiting to sync` : ''}`}
      role="status"
    >
      <span className="conn-dot" aria-hidden="true" />
      {compact ? <span className="sr-only">{text}</span> : <span>{text}</span>}
    </div>
  )
}

// Offline entries the server rejected (4xx) during sync - shown until dismissed.
function FailedSyncBanner({ items, onDismiss }) {
  if (!items.length) return null
  return (
    <div className="error-box failed-sync" role="alert">
      <strong>{items.length} offline transaction{items.length > 1 ? 's were' : ' was'} rejected by the server and not saved:</strong>
      <ul>
        {items.map(f => (
          <li key={f.client_id}>
            <span>{f.tx_date} · {f.description} · {f.category} · {f.currency && f.currency !== 'IDR' ? formatOriginal(f.amount, f.currency) : formatRupiah(f.amount)}: <em>{f.error}</em></span>
            <button className="icon-btn" onClick={() => onDismiss(f.client_id)} aria-label={`Dismiss failed entry ${f.description}`}>
              <IconClose width={12} height={12} />
            </button>
          </li>
        ))}
      </ul>
      {items.length > 1 && <button className="secondary" onClick={() => onDismiss()}>Dismiss all</button>}
    </div>
  )
}

export default function Layout() {
  const { logout, user } = useAuth()
  const { serverOnline, queueSize, failedItems, dismissFailed } = useOffline()
  const { theme, setTheme, toggle: toggleTheme } = useTheme()
  const location = useLocation()
  const navigate = useNavigate()
  const [navMode, setNavMode] = useNavMode()
  const [collapsed, setCollapsed] = useState(() => { try { return localStorage.getItem(COLLAPSE_KEY) === '1' } catch { return false } })
  // sidebar fully hidden (desktop only); takes priority over the icons-only collapse
  const [hidden, setHidden] = useState(() => { try { return localStorage.getItem(HIDDEN_KEY) === '1' } catch { return false } })
  // nav groups ("Money", "Family") the user folded away
  const [closedGroups, setClosedGroups] = useState(() => { try { return JSON.parse(localStorage.getItem(GROUPS_KEY) || '[]') } catch { return [] } })
  const [quickAddOpen, setQuickAddOpen] = useState(false)
  const [moreOpen, setMoreOpen] = useState(false)
  const [gamiRefresh, setGamiRefresh] = useState(0)

  const isAdmin = !!user?.is_admin
  const game = navMode === 'game' && !isAdmin // super admins have no town map
  const onWorld = location.pathname === '/world'
  const familyName = (user?.household_name || '').trim()
  const money = moduleOn(user, 'money')
  const points = !isAdmin && moduleOn(user, 'leaderboard')
  const canAdd = !isAdmin && money && canLogSpending(user)
  const canAddIncome = !isAdmin && money && canManage(user)
  const links = navRoutes(isAdmin ? 'admin' : 'tenant', user)
  const mainLinks = links.filter(r => r.placement !== 'bottom')
  const bottomLinks = links.filter(r => r.placement === 'bottom')
  const mobileTabs = links.filter(r => r.mobile === 'tab')
  const moreLinks = links.filter(r => r.mobile === 'more')
  const inSection = r => location.pathname === routeTo(r) || location.pathname.startsWith(routeTo(r) + '/')
  const moreActive = moreLinks.some(inSection)
  const navItem = r => (
    <li key={r.path}>
      <NavLink to={routeTo(r)} end={routeEnd(r)} title={r.label} aria-label={collapsed ? r.label : undefined}>
        <r.Icon aria-hidden="true" />
        {!collapsed && <span>{r.label}</span>}
      </NavLink>
    </li>
  )

  useEffect(() => {
    document.title = familyName ? `Kinkit · ${familyName}` : 'Kinkit'
    return () => { document.title = 'Kinkit' }
  }, [familyName])
  useEffect(() => onSpendingChanged(() => setGamiRefresh(k => k + 1)), [])
  useEffect(() => { setMoreOpen(false) }, [location.pathname])
  useEffect(() => { try { localStorage.setItem(GROUPS_KEY, JSON.stringify(closedGroups)) } catch { /* ignore */ } }, [closedGroups])
  useEffect(() => { try { localStorage.setItem(HIDDEN_KEY, hidden ? '1' : '0') } catch { /* ignore */ } }, [hidden])
  // Ctrl/Cmd+B hides/shows the sidebar on desktop (ignored while typing, where it means "bold")
  useEffect(() => {
    const onKey = e => {
      if (!(e.ctrlKey || e.metaKey) || e.altKey || e.shiftKey || e.key.toLowerCase() !== 'b') return
      const t = e.target
      if (t && (t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName))) return
      if (!window.matchMedia('(min-width: 641px)').matches) return
      if (readNavMode() === 'game') return // no sidebar to hide in game mode
      e.preventDefault()
      setHidden(h => !h)
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [])
  useEffect(() => { try { localStorage.setItem(COLLAPSE_KEY, collapsed ? '1' : '0') } catch { /* ignore */ } }, [collapsed])

  // Game mode opens on the map once per session when you land on Today.
  useEffect(() => {
    if (game && location.pathname === '/' && takeFirstWorldVisit()) navigate('/world', { replace: true })
  }, [game, location.pathname, navigate])
  // Escape walks back to the map, unless it is closing something else.
  useEffect(() => {
    if (!game || onWorld) return undefined
    const onKey = e => {
      if (e.key !== 'Escape' || e.defaultPrevented || e.ctrlKey || e.metaKey || e.altKey) return
      const t = e.target
      if (t && (t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName) || t.closest?.('form'))) return // keep half-filled forms
      if (document.querySelector('[role="dialog"], .wb-fullscreen') || document.fullscreenElement) return
      if (document.activeElement?.getAttribute?.('aria-expanded') === 'true') return
      navigate('/world')
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [game, onWorld, navigate])

  const enterGameMode = () => {
    takeFirstWorldVisit()
    setNavMode('game')
    navigate('/world')
  }
  const leaveGameMode = () => {
    setNavMode('sidebar')
    if (onWorld) navigate('/')
  }

  const darkMode = theme === 'dark'

  return (
    <div className={`app-shell ${game ? 'nav-game' : hidden ? 'sidebar-hidden' : collapsed ? 'sidebar-collapsed' : ''}`}>
      <a href="#main" className="skip-link">Skip to content</a>

      {!game && (
      <aside id="sidebar" className={`sidebar ${collapsed ? 'collapsed' : ''}`} aria-hidden={hidden || undefined} inert={hidden ? '' : undefined}>
        <div className="sidebar-top">
          {!collapsed && (
            <div className="brand-row">
              <KinkitLogo className="brand-logo" aria-hidden="true" />
              <div className="brand-block">
                <div className="brand">Kinkit</div>
                {familyName && <div className="brand-family" title={familyName}>{familyName}</div>}
              </div>
            </div>
          )}
          <button className="icon-btn collapse-toggle" onClick={() => setCollapsed(c => !c)} title={collapsed ? 'Expand sidebar' : 'Collapse to icons'} aria-label={collapsed ? 'Expand sidebar' : 'Collapse sidebar to icons'} aria-expanded={!collapsed}>
            {collapsed ? <IconExpand /> : <IconCollapse />}
          </button>
        </div>

        <ConnStatus serverOnline={serverOnline} queueSize={queueSize} compact={collapsed} />

        <ul>
          {canAdd && (
            <li>
              <button className="nav-cta" onClick={() => setQuickAddOpen(true)} title={canAddIncome ? 'Add spending or income' : 'Add spending'} aria-label={collapsed ? 'Add' : undefined}>
                <IconPlus />
                {!collapsed && <span>{canAddIncome ? 'Add' : 'Add spending'}</span>}
              </button>
            </li>
          )}
          {points && (
            <li><GamificationBadge collapsed={collapsed} refreshKey={gamiRefresh} /></li>
          )}
          {mainLinks.map((r, i) => {
            const closed = !!r.group && !collapsed && closedGroups.includes(r.group) && !inSection(r)
            const header = r.group && r.group !== mainLinks[i - 1]?.group && !collapsed && (
              <li key={`g-${r.group}`} className="nav-group">
                <button type="button" className="nav-group-btn" aria-expanded={!closedGroups.includes(r.group)}
                  onClick={() => setClosedGroups(g => (g.includes(r.group) ? g.filter(x => x !== r.group) : [...g, r.group]))}>
                  <span>{r.group}</span><IconChevronDown width={14} height={14} aria-hidden="true" />
                </button>
              </li>
            )
            return [header, closed ? null : navItem(r)]
          })}
        </ul>
        {bottomLinks.length > 0 && <ul className="sidebar-bottom-links">{bottomLinks.map(navItem)}</ul>}
        <div className="sidebar-footer">
          <button className="icon-btn theme-toggle" onClick={toggleTheme} title={darkMode ? 'Switch to light mode' : 'Switch to dark mode'} aria-label={darkMode ? 'Switch to light mode' : 'Switch to dark mode'}>
            {darkMode ? <IconSun /> : <IconMoon />}
          </button>
          {!isAdmin && (
            <a href="/docs" className="icon-btn help-btn" title="Help & guide" aria-label="Help and guide">
              <IconGuide />
            </a>
          )}
          {!isAdmin && (
            <button className="icon-btn game-btn" onClick={enterGameMode} title="Game mode: walk a town map" aria-label="Game mode">
              <IconMap />
            </button>
          )}
          {!collapsed && <span className="sidebar-user">{user?.display_name}</span>}
          <button className="icon-btn logout-btn" onClick={logout} title="Log out" aria-label="Log out"><IconLogout /></button>
        </div>
      </aside>
      )}

      {/* mobile (<640px): slim top bar, bottom tabs, FAB */}
      <header className="mobile-topbar">
        <div className="brand-row">
          <KinkitLogo className="brand-logo" aria-hidden="true" />
          <div className="brand-block">
            <div className="brand">Kinkit</div>
            {familyName && <div className="brand-family" title={familyName}>{familyName}</div>}
          </div>
        </div>
        <ConnStatus serverOnline={serverOnline} queueSize={queueSize} />
        {!isAdmin && (
          <a href="/docs" className="icon-btn help-btn" aria-label="Help and guide"><IconGuide width={20} height={20} /></a>
        )}
      </header>

      {!game && (
      <button type="button" className="sidebar-hide-toggle" onClick={() => setHidden(h => !h)}
        title={hidden ? 'Show sidebar (Ctrl+B)' : 'Hide sidebar (Ctrl+B)'} aria-label={hidden ? 'Show sidebar' : 'Hide sidebar completely'}
        aria-expanded={!hidden} aria-controls="sidebar" aria-keyshortcuts="Control+B Meta+B">
        <IconMenu width={18} height={18} aria-hidden="true" />
      </button>
      )}

      <main className="content" id="main" tabIndex={-1}>
        <div className="content-strip" aria-hidden="true" />
        {game && (
          <nav className="game-hud" aria-label="Game mode">
            <div className="game-hud-group">
              {!onWorld && <Link to="/world" className="hud-btn solid"><IconMap width={18} height={18} aria-hidden="true" /> Map</Link>}
              {canAdd && (
                <button type="button" className={`hud-btn${onWorld ? ' solid' : ''}`} onClick={() => setQuickAddOpen(true)}>
                  <IconPlus width={18} height={18} aria-hidden="true" /> <span className="hud-label">{canAddIncome ? 'Add' : 'Add spending'}</span>
                </button>
              )}
              {points && <GamificationBadge collapsed refreshKey={gamiRefresh} />}
            </div>
            <div className="game-hud-group">
              <ConnStatus serverOnline={serverOnline} queueSize={queueSize} />
              <button type="button" className="hud-btn icon-only" onClick={toggleTheme} title={darkMode ? 'Switch to light mode' : 'Switch to dark mode'} aria-label={darkMode ? 'Switch to light mode' : 'Switch to dark mode'}>
                {darkMode ? <IconSun width={18} height={18} aria-hidden="true" /> : <IconMoon width={18} height={18} aria-hidden="true" />}
              </button>
              <button type="button" className="hud-btn hud-fold" onClick={leaveGameMode} aria-label="Use sidebar" title="Use sidebar"><IconMenu width={18} height={18} aria-hidden="true" /> <span className="hud-label">Use sidebar</span></button>
              <button type="button" className="hud-btn icon-only" onClick={logout} title="Log out" aria-label="Log out"><IconLogout width={18} height={18} aria-hidden="true" /></button>
            </div>
          </nav>
        )}
        <FailedSyncBanner items={failedItems} onDismiss={dismissFailed} />
        {!isAdmin && canManage(user) && location.pathname === '/' && <OnboardingChecklist />}
        <Outlet />
      </main>

      {!game && (
      <nav className="mobile-tabbar" aria-label="Main">
        {mobileTabs.map(r => (
          <NavLink key={r.path} to={routeTo(r)} end={routeEnd(r)} className="mobile-tab">
            <r.Icon width={22} height={22} aria-hidden="true" />
            <span>{r.label}</span>
          </NavLink>
        ))}
        <button className={`mobile-tab ${moreActive || moreOpen ? 'active' : ''}`} onClick={() => setMoreOpen(true)} aria-haspopup="dialog" aria-expanded={moreOpen}>
          <IconMore width={22} height={22} aria-hidden="true" />
          <span>More</span>
        </button>
      </nav>
      )}

      {canAdd && !game && (
        <button className="fab" onClick={() => setQuickAddOpen(true)} aria-label={canAddIncome ? 'Add spending or income' : 'Add spending'}>
          <IconPlus width={26} height={26} />
        </button>
      )}

      {moreOpen && !game && (
        <Modal title="More" onClose={() => setMoreOpen(false)} className="sheet">
          {points && <GamificationBadge refreshKey={gamiRefresh} />}
          <ul className="sheet-links">
            {moreLinks.map(r => (
              <li key={r.path}>
                <NavLink to={routeTo(r)} end={routeEnd(r)}>
                  <r.Icon aria-hidden="true" /><span>{r.label}</span><IconChevronRight className="chev" width={16} height={16} aria-hidden="true" />
                </NavLink>
              </li>
            ))}
            {!isAdmin && (
              <li>
                <a href="/docs"><IconGuide aria-hidden="true" /><span>Help</span><IconChevronRight className="chev" width={16} height={16} aria-hidden="true" /></a>
              </li>
            )}
          </ul>
          <label className="sheet-row">
            <span>Theme</span>
            <select value={theme} onChange={e => setTheme(e.target.value)}>
              {THEMES.map(t => <option key={t.id} value={t.id}>{t.label}</option>)}
            </select>
          </label>
          <div className="sheet-row">
            <span className="muted">Signed in as {user?.display_name || user?.username}</span>
            <button className="secondary" onClick={logout}><IconLogout width={16} height={16} aria-hidden="true" /> Log out</button>
          </div>
        </Modal>
      )}

      {quickAddOpen && <QuickAddSpending allowIncome={canAddIncome} onClose={() => setQuickAddOpen(false)} />}
    </div>
  )
}
