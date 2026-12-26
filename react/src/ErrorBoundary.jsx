import { Component } from 'react'

// Last line of defence: a render crash or a chunk that fails to load shows this instead of a blank page.
export default class ErrorBoundary extends Component {
  state = { failed: false }
  static getDerivedStateFromError() { return { failed: true } }
  componentDidCatch(err) { console.error(err) }
  render() {
    if (!this.state.failed) return this.props.children
    return (
      <main className="content" role="alert">
        <div className="card">
          <h1>This page hit a problem</h1>
          <p className="muted">Your saved data is safe. Reload to try again, or check your connection if you are offline.</p>
          <button onClick={() => window.location.reload()}>Reload</button>{' '}
          <a href="/">Go to Today</a>
        </div>
      </main>
    )
  }
}
