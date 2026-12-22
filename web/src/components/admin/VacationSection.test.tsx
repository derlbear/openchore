// @vitest-environment jsdom
import { fireEvent, render, screen } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { api } from '../../api';
import i18n from '../../i18n';
import type { Chore } from '../../types';
import { VacationSection } from './VacationSection';

it('saves a date range and a vacation rule for a chore', async () => {
  await i18n.changeLanguage('en');
  vi.spyOn(api.admin, 'getSetting').mockResolvedValue({ key: 'family_vacation', value: '' });
  vi.spyOn(api.chores, 'list').mockResolvedValue([{ id: 12, title: 'School bag' } as Chore]);
  const save = vi.spyOn(api.admin, 'setSetting').mockResolvedValue({ key: 'family_vacation', value: '' });
  const { unmount } = render(<VacationSection />);
  try {
    fireEvent.click(await screen.findByRole('button', { name: 'Add vacation period' }));
    fireEvent.change(screen.getByLabelText('Last school day'), { target: { value: '2027-01-02' } });
    fireEvent.change(screen.getByLabelText('Last day of vacation'), { target: { value: '2027-01-10' } });
    fireEvent.click(screen.getByText('Choose when chores apply'));
    fireEvent.change(screen.getByLabelText('School bag'), { target: { value: 'regular' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await screen.findByText('Vacation schedule saved.');
    expect(save).toHaveBeenCalledWith('family_vacation', JSON.stringify({
      periods: [{ start: '2027-01-03', end: '2027-01-10' }],
      rules: { 12: 'regular' },
    }));
  } finally {
    unmount();
    vi.restoreAllMocks();
  }
});

it('shows existing vacation periods without changing their stored boundaries', async () => {
  await i18n.changeLanguage('de');
  vi.spyOn(api.admin, 'getSetting').mockResolvedValue({
    key: 'family_vacation',
    value: JSON.stringify({ periods: [{ start: '2027-01-01', end: '2027-01-10' }] }),
  });
  vi.spyOn(api.chores, 'list').mockResolvedValue([]);
  const { unmount } = render(<VacationSection />);
  try {
    const schoolDay = await screen.findByLabelText<HTMLInputElement>('Letzter Schultag');
    expect(schoolDay.value).toBe('2026-12-31');
  } finally {
    unmount();
    vi.restoreAllMocks();
  }
});
