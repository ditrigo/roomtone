import { createRoot } from 'react-dom/client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { BrowserRouter } from 'react-router-dom';
import '@fontsource-variable/onest';
import '@fontsource-variable/manrope';
import { ApiError } from './api';
import { App } from './app';
import { initializeLocale } from './i18n';
import './styles.css';

const client = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 20_000,
      retry: (count, error) => count < 1 && (!(error instanceof ApiError) || error.status === 0 || error.status >= 500),
      networkMode: 'offlineFirst',
    },
  },
});

const root = document.getElementById('root');
if (!root) throw new Error('Missing application root');
void initializeLocale(navigator.languages?.length ? navigator.languages : [navigator.language]).then((language) => {
  document.documentElement.lang = language;
  createRoot(root).render(
    <QueryClientProvider client={client}><BrowserRouter><App /></BrowserRouter></QueryClientProvider>,
  );
});
