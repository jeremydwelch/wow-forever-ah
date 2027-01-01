import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { lazy, StrictMode, Suspense } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter, Route, Routes } from 'react-router'
import { PasswordNeeded } from './api/client'
import { Layout } from './components/Layout'
import { PasswordGate } from './components/PasswordGate'
import { CraftingPage } from './pages/CraftingPage'
import { FlipsPage } from './pages/FlipsPage'
import { HomeRedirect, NotFound, SearchPage } from './pages/SearchPage'
import { StatusPage } from './pages/StatusPage'
import { VendorPage } from './pages/VendorPage'
import './styles.css'

// Loaded only when an item is opened, because the chart library is large.
const ItemPage = lazy(() => import('./pages/ItemPage'))

// Prices change hourly, so a few minutes in memory is fresh enough.
const queries = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 5 * 60_000,
      // Asking again doesn't help without the password.
      retry: (failures, error) => !(error instanceof PasswordNeeded) && failures < 3,
    },
  },
})

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queries}>
      <BrowserRouter>
        <PasswordGate>
          <Suspense fallback={<p className="note page">Loading…</p>}>
            <Routes>
              <Route path="/" element={<HomeRedirect />} />
              <Route path="/houses/:houseId" element={<Layout />}>
                <Route index element={<SearchPage />} />
                <Route path="flips" element={<FlipsPage />} />
                <Route path="vendor" element={<VendorPage />} />
                <Route path="crafting" element={<CraftingPage />} />
                <Route path="status" element={<StatusPage />} />
                <Route path="items/:itemId" element={<ItemPage />} />
              </Route>
              <Route path="*" element={<NotFound />} />
            </Routes>
          </Suspense>
        </PasswordGate>
      </BrowserRouter>
    </QueryClientProvider>
  </StrictMode>,
)
