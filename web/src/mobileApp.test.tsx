// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import i18n from './i18n';
import { ConnectionNotice } from './components/ConnectionNotice';
import { MobileAppSection } from './components/admin/MobileAppSection';
import { CONNECTION_RETRIED_EVENT, serverFetch } from './connection';
import { backups } from './backupApi';
import { HouseholdOverview } from './components/admin/HouseholdOverview';

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it('shares only the picker URL and offers the browser install prompt', async () => {
  await i18n.changeLanguage('en');
  const prompt = vi.fn().mockResolvedValue(undefined);
  const event = Object.assign(new Event('beforeinstallprompt', { cancelable: true }), { prompt });
  window.dispatchEvent(event);
  expect(event.defaultPrevented).toBe(true);

  render(<MobileAppSection />);
  fireEvent.click(screen.getByRole('button', { name: 'Show QR code' }));
  expect((await screen.findByText(`${window.location.origin}/login`)).getAttribute('href')).toBe(`${window.location.origin}/login`);
  fireEvent.click(screen.getByRole('button', { name: 'Install as an app' }));
  expect(prompt).toHaveBeenCalledOnce();
});

it('offers a read-only connection retry and does not replay a failed completion', async () => {
  await i18n.changeLanguage('en');
  const fetchMock = vi.fn().mockRejectedValueOnce(new TypeError('network failure')).mockResolvedValueOnce(
    new Response('{}', { headers: { 'Content-Type': 'application/json' } }),
  );
  vi.stubGlobal('fetch', fetchMock);
  await expect(serverFetch('/api/schedules/1/complete', { method: 'POST' })).rejects.toThrow('network failure');
  const retry = vi.fn();
  window.addEventListener(CONNECTION_RETRIED_EVENT, retry, { once: true });

  render(<ConnectionNotice />);
  expect(screen.getByRole('status').textContent).toContain('Check your home Wi-Fi');
  fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
  await waitFor(() => expect(retry).toHaveBeenCalledOnce());
  expect(fetchMock.mock.calls.map(([url]) => url)).toEqual(['/api/schedules/1/complete', '/api/auth/options']);
  expect(screen.queryByRole('status')).toBeNull();
});

it('shows the latest saved backup beside the approval and backdate counts', async () => {
  await i18n.changeLanguage('en');
  const date = '2026-09-10T09:00:00Z';
  vi.spyOn(backups, 'list').mockResolvedValue([{ name: 'saved.zip', created_at: date, bytes: 42, kind: 'manual' }]);
  const { container } = render(<HouseholdOverview pending={2} backdated={3} />);
  expect(screen.getByText('2')).toBeTruthy();
  expect(screen.getByText('3')).toBeTruthy();
  await waitFor(() => expect(container.querySelector('time')?.dateTime).toBe(date));
});
