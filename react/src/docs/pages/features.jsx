import { H2, Callout, Table } from '../components.jsx'

export const slug = 'features'
export const title = 'Turn features on or off'
export const section = 'settings-data'
export const summary = 'Hide the parts of Kinkit your family does not use, and bring them back any time.'

export function Content() {
  return (
    <>
      <p>The family admin and parents can open <strong>Settings › Features</strong> on the web and untick anything the family does not use. On the phone app it is under <strong>More › Settings › Features</strong>. Everything starts switched on.</p>

      <Table head={['Feature', 'What it covers']} rows={[
        ['Money', 'Dashboard, spending, income, recurring, budget, Add spending, budget alerts'],
        ['Bills', 'Bills, debts and money owed to you'],
        ['Savings', 'Savings goals and assets'],
        ['Calendar', 'Family activities'],
        ['Reminders', 'Reminders and their chat messages'],
        ['Chores', 'Chores, approvals and rewards'],
        ['Leaderboard', 'Points, streaks and badges'],
        ['Lists', 'Shopping lists and staples'],
        ['Meals', 'Meal plan, meal requests and the weekly menu message'],
        ['Widgets', 'Custom screens'],
      ]} />

      <H2>What happens when you turn one off</H2>
      <p>It applies to the whole family. The page leaves the menu and the town map, its section leaves Today and the morning digest, its chat commands answer that it is turned off, and it stops sending messages. A widget for it says it is turned off. Today and Settings always stay.</p>
      <Callout type="note">
        <p>Nothing is deleted. Recurring entries are still recorded while Money is off, and turning a feature back on shows everything as before. This is about tidying the screen, not about restricting access: use <a href="/docs/roles">roles</a> for that.</p>
      </Callout>
      <p>Other phones and browsers pick up the change the next time they open Kinkit.</p>
    </>
  )
}
