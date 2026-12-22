import { useSyncExternalStore } from 'react';

type InstallPrompt = Event & { prompt: () => Promise<unknown> };
let installPrompt: InstallPrompt | null = null;
const listeners = new Set<() => void>();

function update(prompt: InstallPrompt | null) {
  installPrompt = prompt;
  listeners.forEach(listener => listener());
}

if (typeof window !== 'undefined') {
  window.addEventListener('beforeinstallprompt', event => {
    event.preventDefault();
    update(event as InstallPrompt);
  });
  window.addEventListener('appinstalled', () => update(null));
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

export function useMobileInstall() {
  return useSyncExternalStore(subscribe, () => !!installPrompt);
}

export async function installMobileApp() {
  const prompt = installPrompt;
  if (!prompt) return;
  update(null);
  await prompt.prompt();
}

export function profilePickerURL(origin: string) {
  return new URL('/login', origin).href;
}
