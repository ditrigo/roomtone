import { useQuery } from '@tanstack/react-query';
import { api } from './api';

export const sourceCodeURL = (import.meta.env.VITE_SOURCE_URL as string | undefined) || 'https://github.com/ditrigo/roomtone';

export function useServerInfo() {
  return useQuery({ queryKey: ['server-info'], queryFn: ({ signal }) => api.serverInfo(signal), retry: false, staleTime: 30_000 });
}
