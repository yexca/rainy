import '@fontsource-variable/inter'
import './index.css'

import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'

import { i18nReady } from '@/lib/i18n'

import { App } from './app'

const container = document.getElementById('root')
if (!container) throw new Error('Missing #root element')

// The first paint already has the listener's language: no raw keys and no flash of English.
void i18nReady.then(() => {
  createRoot(container).render(
    <StrictMode>
      <App />
    </StrictMode>,
  )
})
