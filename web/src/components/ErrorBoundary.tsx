import { Component, ErrorInfo, ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { AlertTriangle } from 'lucide-react'
import { Button } from './ui'

// Keeps a rendering error in one page from blanking the whole app: the
// navigation stays usable and the page can be retried. Layout keys it by
// route, so moving to another page also clears the error.
export default class ErrorBoundary extends Component<{ children: ReactNode }, { error: Error | null }> {
  state = { error: null as Error | null }

  static getDerivedStateFromError(error: Error) {
    return { error }
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error('Page crashed:', error, info.componentStack)
  }

  render() {
    if (this.state.error) {
      return <PageError error={this.state.error} onRetry={() => this.setState({ error: null })} />
    }
    return this.props.children
  }
}

function PageError({ error, onRetry }: { error: Error; onRetry: () => void }) {
  const { t } = useTranslation()
  return (
    <div role="alert" className="mx-auto max-w-lg mt-16 rounded border border-brand-coral/30 bg-ocean-surface p-6 text-center">
      <AlertTriangle className="mx-auto text-brand-coral" size={28} />
      <h2 className="mt-3 font-display text-lg text-text-bright">{t('common.pageError.title')}</h2>
      <p className="mt-2 text-xs text-text-primary">{t('common.pageError.body')}</p>
      <pre className="mt-4 max-h-24 overflow-auto rounded bg-ocean-deep px-3 py-2 text-left font-mono text-3xs text-text-muted whitespace-pre-wrap">
        {error.message}
      </pre>
      <div className="mt-5 flex justify-center gap-2">
        <Button variant="primary" onClick={onRetry}>{t('common.pageError.retry')}</Button>
        <Button onClick={() => window.location.reload()}>{t('common.pageError.reload')}</Button>
      </div>
    </div>
  )
}
