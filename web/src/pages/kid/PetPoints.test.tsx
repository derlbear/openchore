// @vitest-environment jsdom
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, expect, it } from 'vitest';
import i18n from '../../i18n';
import type { Reward } from '../../types';
import { PetPointsHistory, RewardPrice } from './PetPoints';
import { rewardBalance } from './rewardAvailability';

afterEach(async () => {
  cleanup();
  await i18n.changeLanguage('en');
});

it('explains a negative balance and its cause in German', async () => {
  await i18n.changeLanguage('de');
  render(<PetPointsHistory account={{
    balance: -4,
    history: [{ id: 1, amount: -4, reason: 'chore_undo', label: 'Zimmer', created_at: '2026-01-02T10:00:00Z' }],
  }} />);
  expect(screen.getByText('-4 Tierpunkte')).toBeTruthy();
  expect(screen.getByText('Tierpunkteverlauf')).toBeTruthy();
  expect(screen.getByText('Zimmer')).toBeTruthy();
  expect(screen.getByText('Aufgabe zurückgenommen')).toBeTruthy();
});

it('shows a paw price and never substitutes regular points', async () => {
  await i18n.changeLanguage('en');
  const reward: Reward = {
    id: 1, name: 'Wash my animal', description: '', cost: 5, effective_cost: 5,
    active: true, shareable: false, pet_action: 'wash', uses_pet_points: true,
    created_by: 1, created_at: '2026-01-02T10:00:00Z',
  };
  render(<RewardPrice reward={reward} confirm />);
  expect(screen.getByRole('img', { name: '5 pet points' }).querySelector('svg')).toBeTruthy();
  expect(rewardBalance(reward, 100, 2)).toBe(2);
  expect(rewardBalance(reward, 100)).toBeUndefined();
  expect(rewardBalance({ ...reward, uses_pet_points: false }, 100, 2)).toBe(100);
});
