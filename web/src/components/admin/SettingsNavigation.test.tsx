// @vitest-environment jsdom
import { fireEvent, render, screen } from '@testing-library/react';
import { expect, it } from 'vitest';
import i18n from '../../i18n';
import { SettingsNavigation } from './SettingsNavigation';

it('shows just the selected section and keeps drafts when switching', async () => {
  await i18n.changeLanguage('en');
  const { unmount } = render(<SettingsNavigation sections={{
    general: <input aria-label="Address" defaultValue="Initial" />,
    tablet: 'Tablet settings',
    tasks: 'Task settings',
    farm: 'Farm settings',
    integrations: 'Integration settings',
    config: 'Configuration tools',
    backup: 'Backup settings',
  }} />);
  try {
    fireEvent.change(screen.getByRole('textbox', { name: 'Address' }), { target: { value: 'Draft' } });
    const backup = screen.getByRole('button', { name: 'Backups' });
    fireEvent.click(backup);
    expect(backup.getAttribute('aria-current')).toBe('true');
    expect(screen.queryByRole('textbox', { name: 'Address' })).toBeNull();
    expect(screen.getAllByRole('region')).toHaveLength(1);
    fireEvent.click(screen.getByRole('button', { name: 'General' }));
    expect((screen.getByRole('textbox', { name: 'Address' }) as HTMLInputElement).value).toBe('Draft');
  } finally {
    unmount();
  }
});
