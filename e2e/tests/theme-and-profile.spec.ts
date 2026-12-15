import { test, expect, type Page } from '@playwright/test';
import { selectUser, authHeaders } from './helpers/setup';

/** Open the "Me" sheet from the avatar at the top of a person's screen. */
async function openMe(page: Page, name: string) {
  await page.getByRole('button', { name: `${name}: settings` }).click();
  await expect(page.getByRole('dialog', { name: 'Me' })).toBeVisible();
}

test.describe('Theme and Profile', () => {
  test('child can switch themes', async ({ page }) => {
    await selectUser(page, 'Emma');
    await expect(page.locator('body')).toContainText('pts', { timeout: 10_000 });
    const skinRoot = page.locator('[data-theme][data-person]').first();
    await expect(skinRoot).toHaveAttribute('data-theme', 'sunroom');

    await openMe(page, 'Emma');
    await page.getByRole('radio', { name: 'Tint' }).click();
    await expect(page.getByRole('radio', { name: 'Tint' })).toHaveAttribute('aria-checked', 'true');
    // The whole screen re-skins at once.
    await expect(skinRoot).toHaveAttribute('data-theme', 'tint');

    // Verify theme is persisted via API
    await expect.poll(async () => {
      const resp = await page.request.get('/api/users/3', { headers: await authHeaders(3) });
      return (await resp.json()).theme;
    }).toBe('tint');

    // Put Emma back in her own skin for the rest of the suite.
    await page.getByRole('radio', { name: 'Sunroom' }).click();
    await expect(skinRoot).toHaveAttribute('data-theme', 'sunroom');
    await expect.poll(async () => {
      const resp = await page.request.get('/api/users/3', { headers: await authHeaders(3) });
      return (await resp.json()).theme;
    }).toBe('sunroom');
  });

  test('child can pick their colour', async ({ page }) => {
    await selectUser(page, 'Emma');
    await expect(page.locator('body')).toContainText('pts', { timeout: 10_000 });
    await openMe(page, 'Emma');

    await page.getByRole('radio', { name: 'Lilac' }).click();
    await expect(page.locator('[data-theme][data-person]').first()).toHaveAttribute('data-person', 'lilac');
    await expect.poll(async () => {
      const resp = await page.request.get('/api/users/3', { headers: await authHeaders(3) });
      return (await resp.json()).color;
    }).toBe('lilac');

    // Restore the seeded colour.
    await page.getByRole('radio', { name: 'Coral' }).click();
    await expect(page.locator('[data-theme][data-person]').first()).toHaveAttribute('data-person', 'coral');
  });

  test('TTS toggle persists preference', async ({ page }) => {
    await selectUser(page, 'Emma');
    await expect(page.locator('body')).toContainText('pts', { timeout: 10_000 });

    // Emma is 11, so TTS defaults to off.
    await openMe(page, 'Emma');
    const toggle = page.getByRole('switch', { name: /read chores aloud/i });
    const before = await toggle.getAttribute('aria-checked');
    await toggle.click();
    await expect(toggle).toHaveAttribute('aria-checked', before === 'true' ? 'false' : 'true');

    // Verify localStorage was set
    const ttsValue = await page.evaluate((userId) => localStorage.getItem(`openchore_tts_${userId}`), 3);
    expect(ttsValue).toBe(before === 'true' ? '0' : '1');

    // Put it back.
    await toggle.click();
    await expect(toggle).toHaveAttribute('aria-checked', before ?? 'false');
  });

  test('logout returns to profile selection', async ({ page }) => {
    await selectUser(page, 'Emma');
    await expect(page.locator('body')).toContainText('pts', { timeout: 10_000 });

    await openMe(page, 'Emma');
    await page.getByRole('button', { name: /sign out/i }).click();
    await expect(page).toHaveURL('/login');
  });

  test('tablet preferences scope the picker and expire an inactive child session', async ({ page }) => {
    await page.route('**/api/family/preferences', route => route.fulfill({ json: { idle_seconds: 15, color_mode: 'dark' } }));
    await page.clock.install();
    await page.goto('/login');
    await expect(page.locator('[data-theme="house-dark"]').first()).toBeVisible();
    await page.getByRole('button', { name: 'Select profile for Emma', exact: true }).click();
    await expect(page).toHaveURL('/');
    await expect(page.locator('[data-theme="sunroom"][data-family-palette="house-dark"]').first()).toBeVisible();
    await page.clock.fastForward(10_000);
    await page.keyboard.press('Shift');
    await page.clock.fastForward(10_000);
    await expect(page.getByRole('button', { name: 'Done', exact: true })).toBeVisible();
    await page.clock.fastForward(6_000);
    await expect(page).toHaveURL('/login');
    expect((await page.request.get('/api/auth/me')).status()).toBe(401);
  });

  for (const [name, skin] of [['Emma', 'sunroom'], ['Lily', 'tint'], ['Noah', 'blocks']]) {
    test(`Done signs out a child without a PIN in ${skin}`, async ({ page }) => {
      await page.setViewportSize({ width: 320, height: 480 });
      await selectUser(page, name);
      await expect(page.locator('[data-theme][data-person]').first()).toHaveAttribute('data-theme', skin);
      const done = page.getByRole('button', { name: 'Done', exact: true });
      await expect(done).toBeInViewport({ ratio: 1 });

      await page.getByRole('link', { name: 'Rewards', exact: true }).click();
      await expect(page).toHaveURL('/rewards');
      await expect(done).toBeInViewport({ ratio: 1 });

      await page.getByRole('link', { name: 'Week', exact: true }).click();
      await expect(page).toHaveURL('/week');
      await page.setViewportSize({ width: 320, height: 320 });
      await expect.poll(() => page.evaluate(() => {
        window.scrollTo(0, document.documentElement.scrollHeight);
        return window.scrollY;
      })).toBeGreaterThan(0);
      await expect(done).toBeInViewport({ ratio: 1 });

      await done.click();
      await expect(page).toHaveURL('/login');
      await expect(page.getByRole('button', { name: `Select profile for ${name}`, exact: true })).toBeVisible();
      expect((await page.request.get('/api/auth/me')).status()).toBe(401);
    });
  }
});
