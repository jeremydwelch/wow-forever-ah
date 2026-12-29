import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { lazy, StrictMode, Suspense } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter, Route, Routes } from 'react-router'
import { Layout } from './components/Layout'
import { HomeRedirect, NotFound, SearchPage } from './pages/SearchPage'
import './styles.css'

// Loaded only when an item is opened, because the chart library is large.
const ItemPage = lazy(() => import('./pages/ItemPage'))

// Prices change hourly, so a few minutes in memory is fresh enough.
const queries = new QueryClient({ defaultOptions: { queries: { staleTime: 5 * 60_000 } } })

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queries}>
      <BrowserRouter>
        <Suspense fallback={<p className="note page">Loading…</p>}>
          <Routes>
            <Route path="/" element={<HomeRedirect />} />
            <Route path="/houses/:houseId" element={<Layout />}>
              <Route index element={<SearchPage />} />
              <Route path="items/:itemId" element={<ItemPage />} />
            </Route>
            <Route path="*" element={<NotFound />} />
          </Routes>
        </Suspense>
      </BrowserRouter>
    </QueryClientProvider>
  </StrictMode>,
)
