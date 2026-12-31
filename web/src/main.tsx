import '@fontsource-variable/inter'
import './index.css'

import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'

import { i18nReady } from '@/lib/i18n'

import { App } from './app'

const container = document.getElementById('root')
if (!container) throw new Error('Missing #root element')

void i18nReady.then(() => {
  createRoot(container).render(
    <StrictMode>
      <App />
    </StrictMode>,
  )
})
