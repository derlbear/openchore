import { useSyncExternalStore } from 'react';

let unavailable = false;
const listeners = new Set<() => void>();
export const CONNECTION_RETRIED_EVENT = 'openchore:connection-retried';

function setUnavailable(value: boolean) {
  if (unavailable === value) return;
  unavailable = value;
  listeners.forEach(listener => listener());
}

if (typeof window !== 'undefined') {
  window.addEventListener('offline', () => setUnavailable(true));
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

export function useServerUnavailable() {
  return useSyncExternalStore(subscribe, () => unavailable);
}

export async function serverFetch(input: string, init?: RequestInit): Promise<Response> {
  try {
    const response = await fetch(input, init);
    if (response.status === 502 || response.status === 504 ||
      (response.status === 503 && !response.headers.get('Content-Type')?.includes('application/json'))) {
      setUnavailable(true);
    }
    return response;
  } catch (error) {
    if (error instanceof TypeError) setUnavailable(true);
    throw error;
  }
}

export async function retryConnection() {
  try {
    const response = await serverFetch('/api/auth/options', { cache: 'no-store', signal: AbortSignal.timeout(5000) });
    if (response.ok && response.headers.get('Content-Type')?.includes('application/json')) {
      setUnavailable(false);
      window.dispatchEvent(new Event(CONNECTION_RETRIED_EVENT));
    }
  } catch {
    // Keep the connection message visible until the server answers.
  }
}
