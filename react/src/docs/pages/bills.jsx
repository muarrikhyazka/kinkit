import { H2, Roles, Callout } from '../components.jsx'

export const slug = 'bills'
export const title = 'Bills and debts'
export const section = 'money'
export const summary = 'Track what is due, what you owe and what is owed to you.'

export function Content() {
  return (
    <>
      <p>The <strong>Bills</strong> page lists three kinds of entry: a <strong>bill</strong> to pay, a <strong>debt</strong> to pay back, and money <strong>owed to you</strong>. Each has an amount and, if you like, a due date and a note.</p>

      <H2>Add and pay</H2>
      <Roles who={['admin', 'parent']} />
      <ul>
        <li>Press <strong>Add</strong>. Tick <strong>Repeats every month</strong> for rent, electricity and the like; a monthly entry needs a due date.</li>
        <li>Press <strong>Pay</strong> (or <strong>Received</strong>) to record a payment. Leave the full amount to settle it, or enter part of it.</li>
        <li>A settled monthly bill moves to next month by itself.</li>
        <li><strong>History</strong> lists the payments. The latest one can be undone.</li>
      </ul>
      <Callout type="note">
        <p>Recording a payment does not add a spending entry. Log it under Spending too if it should count against your budget.</p>
      </Callout>

      <H2>Reminders</H2>
      <p>Entries that are overdue or due within 7 days show on <strong>Today</strong>, in the morning digest and in the chat bot&apos;s <code>/today</code>. Kids do not see them there.</p>
    </>
  )
}
