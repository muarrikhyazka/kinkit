// Features a family can switch off (web: Settings > Features).
// Keys mirror backend-go/modules.go and react/src/modules.js.

const kModules = <({String key, String label, String hint})>[
  (key: 'money', label: 'Money', hint: 'Dashboard, spending, income, recurring and budget'),
  (key: 'bills', label: 'Bills', hint: 'Bills, debts and money owed to you'),
  (key: 'savings', label: 'Savings', hint: 'Savings goals and assets'),
  (key: 'calendar', label: 'Calendar', hint: 'Family activities'),
  (key: 'reminders', label: 'Reminders', hint: 'Reminders and their messages'),
  (key: 'chores', label: 'Chores', hint: 'Chores, approvals and rewards'),
  (key: 'leaderboard', label: 'Leaderboard', hint: 'Points, streaks and badges'),
  (key: 'lists', label: 'Lists', hint: 'Shopping lists and staples'),
  (key: 'meals', label: 'Meals', hint: 'Meal plan and requests'),
  (key: 'widgets', label: 'Widgets', hint: 'Your own screens'),
];
