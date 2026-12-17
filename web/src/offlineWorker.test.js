import { readFileSync } from 'node:fs';
import { runInNewContext } from 'node:vm';
import { expect, it, vi } from 'vitest';

const publicFile = name => new URL(`../public/${name}`, import.meta.url);

it('launches the installed app at the picker', () => {
  const manifest = JSON.parse(readFileSync(publicFile('manifest.json'), 'utf8'));
  expect(manifest.start_url).toBe('/login');
  expect(manifest.display).toBe('standalone');
});

it('serves a generic fallback for failed app navigations and leaves family data on the network', async () => {
  const origin = 'https://openchore.example.test';
  const fallback = new Response('Offline');
  const fetch = vi.fn().mockRejectedValue(new TypeError('network failure'));
  const caches = { match: vi.fn().mockResolvedValue(fallback) };
  const handlers = new Map();
  const self = {
    location: { origin },
    addEventListener: (type, handler) => handlers.set(type, handler),
  };
  runInNewContext(readFileSync(publicFile('sw.js'), 'utf8'), { self, URL, Response, fetch, caches });

  const navigate = (url, method = 'GET', mode = 'navigate') => {
    const respondWith = vi.fn();
    handlers.get('fetch')?.({ request: { url: origin + url, method, mode }, respondWith });
    return respondWith;
  };

  for (const path of ['/api/users', '/uploads/photo.jpg', '/tts/audio.mp3']) {
    expect(navigate(path)).not.toHaveBeenCalled();
  }
  expect(navigate('/login', 'POST')).not.toHaveBeenCalled();
  expect(navigate('/assets/app.js', 'GET', 'cors')).not.toHaveBeenCalled();
  const respondWith = navigate('/login');
  expect(fetch).toHaveBeenCalledOnce();
  await expect(respondWith.mock.calls[0][0]).resolves.toBe(fallback);
  expect(caches.match).toHaveBeenCalledWith('/offline.html', { cacheName: 'openchore-offline-v1' });
  fetch.mockResolvedValueOnce(new Response(null, { status: 502 }));
  await expect(navigate('/login').mock.calls[0][0]).resolves.toBe(fallback);
});
