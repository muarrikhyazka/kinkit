// Features a family can switch off (Settings > Features). Keys mirror backend-go/modules.go.
export const MODULES = [
  { key: 'money', label: 'Money', hint: 'Dashboard, spending, income, recurring and budget, plus Add spending and budget alerts.' },
  { key: 'bills', label: 'Bills', hint: 'Bills, debts and money owed to you.' },
  { key: 'savings', label: 'Savings', hint: 'Savings goals and assets.' },
  { key: 'calendar', label: 'Calendar', hint: 'Family activities.' },
  { key: 'reminders', label: 'Reminders', hint: 'Reminders and their chat messages.' },
  { key: 'chores', label: 'Chores', hint: 'Chores, approvals and rewards.' },
  { key: 'leaderboard', label: 'Leaderboard', hint: 'Points, streaks and badges.' },
  { key: 'lists', label: 'Lists', hint: 'Shopping lists and staples.' },
  { key: 'meals', label: 'Meals', hint: 'Meal plan, meal requests and the weekly menu message.' },
  { key: 'widgets', label: 'Widgets', hint: 'Custom screens for phones, TVs and monitors. Existing TV links keep working.' },
]

export const moduleOn = (user, key) => !user?.disabled_modules?.includes(key)
