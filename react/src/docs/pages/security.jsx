import { H2, Callout, Steps } from '../components.jsx'

export const slug = 'security'
export const title = 'Sign-in security and deleting your account'
export const section = 'settings-data'
export const summary = 'Two-step sign-in, password reset, Google sign-in, handing over and deleting.'

export function Content() {
  return (
    <>
      <p>Everything here is under <strong>Settings › Your account</strong> and applies to your own login.</p>

      <H2>Two-step sign-in</H2>
      <Steps>
        <li>Press <strong>Turn on</strong> and confirm your password.</li>
        <li>Scan the QR code with an authenticator app, then type the 6-digit code it shows.</li>
        <li>Save the <strong>recovery codes</strong>. Each one works once if you lose your phone.</li>
      </Steps>
      <Callout type="note">
        <p>If a family member loses both, the family admin can set a new password for them under Members, which turns two-step sign-in off. A family admin who loses both needs help from whoever runs the server.</p>
      </Callout>

      <H2>Forgot your password</H2>
      <p>On the Log in screen choose <strong>Forgot your password?</strong>. The link we email works for one hour. It needs email to be set up on the server; if nothing arrives, ask the family admin to set a new password for you.</p>

      <H2>Google sign-in</H2>
      <p>If the person running your server has set it up, the Log in screen has a Google button, and you can connect or disconnect Google here.</p>

      <H2>Signed-in devices</H2>
      <p><strong>Sign out everywhere else</strong> ends your sessions on other phones and browsers. Changing your password does the same.</p>

      <H2>Hand over family admin</H2>
      <p>The family admin can make another member the admin. The former admin becomes a parent.</p>

      <H2>Delete your account</H2>
      <p>The family admin deletes the whole household: every member, record and photo. Anyone else deletes only their own login. This cannot be undone, so download a <a href="/docs/import-export">full backup</a> first.</p>
    </>
  )
}
