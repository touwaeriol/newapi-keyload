import { Component, type ErrorInfo, type ReactNode } from 'react'

/** Prototype: top-level error boundary, so a render error shows a message instead of a blank page. */
export class ProtoErrorBoundary extends Component<{ children: ReactNode }, { error: Error | null }> {
  state = { error: null as Error | null }

  static getDerivedStateFromError(error: Error) {
    return { error }
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    // eslint-disable-next-line no-console
    console.error('[prototype] render error', error, info.componentStack)
  }

  render() {
    if (!this.state.error) return this.props.children
    return (
      <div style={{ font: '14px/1.6 system-ui, sans-serif', maxWidth: 760, margin: '48px auto', padding: '20px 24px', border: '1px solid #f3b4b4', borderRadius: 10, background: '#fff6f6', color: '#7a1f1f', whiteSpace: 'pre-wrap', wordBreak: 'break-word' }} data-testid='proto-error'>
        <strong>原型渲染出错</strong>（请把下面的信息发给开发）
        {'\n\n'}
        {String(this.state.error.stack || this.state.error.message)}
        {'\n\n'}
        <button type='button' onClick={() => { window.location.hash = '#/sign-in'; this.setState({ error: null }) }} style={{ padding: '4px 12px', border: '1px solid #c88', borderRadius: 6, background: '#fff' }}>
          回到登录页
        </button>
      </div>
    )
  }
}
