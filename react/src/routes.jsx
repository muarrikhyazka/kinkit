import Dashboard from './pages/Dashboard.jsx'
import Budgeting from './pages/Budgeting.jsx'
import Spending from './pages/Spending.jsx'
import Assets from './pages/Assets.jsx'
import Setup from './pages/Setup.jsx'
import Integrations from './pages/Integrations.jsx'
import Admin from './pages/Admin.jsx'
import AdminStats from './pages/AdminStats.jsx'
import Recurring from './pages/Recurring.jsx'
import Income from './pages/Income.jsx'
import Goals from './pages/Goals.jsx'
import Family from './pages/Family.jsx'
import Members from './pages/Members.jsx'
import Account from './pages/Account.jsx'
import Features from './pages/Features.jsx'
import { moduleOn } from './modules.js'
import ImportExport from './pages/ImportExport.jsx'
import DisplaySettings from './pages/DisplaySettings.jsx'
import Today from './pages/Today.jsx'
import Bills from './pages/Bills.jsx'
import Reminders from './pages/Reminders.jsx'
import Chores from './pages/Chores.jsx'
import Lists from './pages/Lists.jsx'
import MealPlan from './pages/MealPlan.jsx'
import BotKeywords from './pages/BotKeywords.jsx'
import Calendar from './pages/Calendar.jsx'
import Widgets from './pages/Widgets.jsx'
import GameWorld from './game/GameWorld.jsx'
import { IconGoal } from './moneyIcons.jsx'
import { IconDashboard, IconBudget, IconSpending, IconSetup, IconShield, IconToday, IconChores, IconList, IconMeals, IconBell, IconCalendar, IconWidgets, IconLeaderboard, IconMap, IconBills } from './icons.jsx'

/**
 * SINGLE SOURCE OF TRUTH for in-app pages. App.jsx builds the <Route>s from
 * this list and Layout.jsx builds the sidebar, mobile bottom bar and "More"
 * sheet from it.
 *
 *   path:      route path under "/" ('' = index)
 *   label:     nav label
 *   Icon:      nav icon
 *   Component: page component (single-page section)
 *   tabs:      [{ path, label, Component, roles? }] - section with tabs at
 *              /<path>/<tab.path>; "/<path>" redirects to the first tab the
 *              user may see. Use instead of Component.
 *   area:      'tenant' (household pages; super admin is redirected away)
 *              | 'admin' (platform admin pages)
 *   roles:     household roles allowed to see it (default: all). The backend
 *              enforces permissions anyway. This only hides useless menus.
 *              Settings tabs: Members and Your account are open to every role
 *              (non-managers see Members read-only); the rest are owner/parent.
 *   mobile:    'tab' -> bottom tab bar (keep to ~4) | 'more' -> "More" sheet
 *   placement: 'bottom' -> pinned to the sidebar bottom (settings-like)
 *   group:     sidebar group heading shown above the first item of a run
 *              of items with the same group (e.g. 'Money')
 *   module:    feature key (modules.js); the page is hidden when the family turned it off
 *   nav:       false to register the route without any nav entry (the game-mode
 *              town map at /world uses this; it also has no building of its own)
 */
const ALL = ['owner', 'parent', 'kid', 'viewer']
const MANAGERS = ['owner', 'parent']
const READERS = ['owner', 'parent', 'viewer']

export const APP_ROUTES = [
  { path: '', label: 'Today', Icon: IconToday, Component: Today, area: 'tenant', mobile: 'tab' },
  { path: 'calendar', module: 'calendar', label: 'Calendar', Icon: IconCalendar, Component: Calendar, area: 'tenant', mobile: 'more' },
  { path: 'reminders', module: 'reminders', label: 'Reminders', Icon: IconBell, Component: Reminders, area: 'tenant', mobile: 'tab' },
  { path: 'dashboard', module: 'money', label: 'Dashboard', Icon: IconDashboard, Component: Dashboard, area: 'tenant', mobile: 'more', group: 'Money' },
  {
    path: 'transactions', module: 'money', label: 'Transactions', Icon: IconSpending, area: 'tenant', mobile: 'tab', group: 'Money',
    tabs: [
      { path: 'spending', label: 'Spending', Component: Spending },
      { path: 'income', label: 'Income', Component: Income, roles: READERS },
      { path: 'recurring', label: 'Recurring', Component: Recurring, roles: READERS },
    ],
  },
  { path: 'budget', module: 'money', label: 'Budget', Icon: IconBudget, Component: Budgeting, area: 'tenant', mobile: 'more', roles: READERS, group: 'Money' },
  { path: 'bills', module: 'bills', label: 'Bills', Icon: IconBills, Component: Bills, area: 'tenant', mobile: 'more', group: 'Money' },
  {
    path: 'savings', module: 'savings', label: 'Savings', Icon: IconGoal, area: 'tenant', mobile: 'more', roles: READERS, group: 'Money',
    tabs: [
      { path: 'goals', label: 'Goals', Component: Goals },
      { path: 'assets', label: 'Assets', Component: Assets },
    ],
  },
  { path: 'family', module: 'leaderboard', label: 'Leaderboard', Icon: IconLeaderboard, Component: Family, area: 'tenant', mobile: 'more', group: 'Family' },
  { path: 'chores', module: 'chores', label: 'Chores', Icon: IconChores, Component: Chores, area: 'tenant', mobile: 'tab', group: 'Family' },
  { path: 'lists', module: 'lists', label: 'Lists', Icon: IconList, Component: Lists, area: 'tenant', mobile: 'more', group: 'Family' },
  { path: 'meals', module: 'meals', label: 'Meals', Icon: IconMeals, Component: MealPlan, area: 'tenant', mobile: 'more', group: 'Family' },
  { path: 'widgets', module: 'widgets', label: 'Widgets', Icon: IconWidgets, Component: Widgets, area: 'tenant', mobile: 'more', group: 'Family' },
  {
    path: 'settings', label: 'Settings', Icon: IconSetup, area: 'tenant', mobile: 'more', placement: 'bottom',
    tabs: [
      { path: 'general', label: 'Categories & accounts', Component: Setup, roles: MANAGERS },
      { path: 'members', label: 'Members', Component: Members },
      { path: 'account', label: 'Your account', Component: Account },
      { path: 'bots', label: 'Bots', Component: Integrations, roles: MANAGERS },
      { path: 'chat-keywords', label: 'Chat keywords', Component: BotKeywords, roles: MANAGERS },
      { path: 'data', label: 'Data & devices', Component: ImportExport, roles: MANAGERS },
      { path: 'features', label: 'Features', Component: Features, roles: MANAGERS },
      { path: 'display', label: 'Display', Component: DisplaySettings },
    ],
  },

  // Game mode's town map. Reached from the HUD, the sidebar's "Game mode" button and Settings > Display.
  { path: 'world', label: 'Town map', Icon: IconMap, Component: GameWorld, area: 'tenant', nav: false },

  // Super admin manages the platform, not personal finances.
  { path: 'admin', label: 'Accounts', Icon: IconShield, Component: Admin, area: 'admin', mobile: 'tab' },
  { path: 'admin/stats', label: 'Platform Stats', Icon: IconDashboard, Component: AdminStats, area: 'admin', mobile: 'tab' },
]

// Old URLs (bookmarks, links in bot messages) keep working.
export const LEGACY_REDIRECTS = {
  spending: '/transactions/spending',
  income: '/transactions/income',
  recurring: '/transactions/recurring',
  budgeting: '/budget',
  goals: '/savings/goals',
  assets: '/savings/assets',
  setup: '/settings/general',
  integrations: '/settings/bots',
  'import-export': '/settings/data',
  guide: '/docs', // the in-app Help page moved to the public docs site
  help: '/docs',
  'home/reminders': '/reminders', // Reminders moved from a Home tab to its own page
  // Home was a tabbed section (Chores / Lists / Meals); each is its own page now
  home: '/chores',
  'home/chores': '/chores',
  'home/lists': '/lists',
  'home/meals': '/meals',
}

const roleOf = user => user?.role || 'owner' // legacy sessions without a role are the owner
export const canSee = (item, user) => (item.roles || ALL).includes(roleOf(user)) && (!item.module || moduleOn(user, item.module))
export const visibleTabs = (route, user) => (route.tabs || []).filter(t => canSee(t, user))

export const routeTo = r => '/' + r.path
// NavLink `end` so "/" and "/admin" aren't active on their sub-pages.
export const routeEnd = r => r.path === '' || APP_ROUTES.some(o => o !== r && o.path.startsWith(r.path + '/'))
export const navRoutes = (area, user) => APP_ROUTES.filter(r =>
  r.area === area && r.nav !== false && canSee(r, user) && (!r.tabs || visibleTabs(r, user).length > 0))
