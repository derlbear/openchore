// @vitest-environment jsdom
import { fireEvent, render, screen } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import i18n from '../../i18n';
import { backups } from '../../backupApi';
import { RestoreBackup } from './BackupSection';

it('validates the archive before requesting a confirmed setup restore', async () => {
  await i18n.changeLanguage('en');
  const preview = vi.spyOn(backups, 'preview').mockResolvedValue({
    id: 'opaque-id', created_at: '2026-03-16T08:30:00Z', application: 'test',
    migrations: { upstream: 32, family: 3 }, users: 2, chores: 3, completions: 4,
  });
  const confirm = vi.spyOn(backups, 'confirm').mockResolvedValue(undefined);
  const { unmount } = render(<RestoreBackup setup />);
  try {
    const file = new File(['test archive'], 'archive.zip', { type: 'application/zip' });
    fireEvent.change(screen.getByLabelText('Choose a backup ZIP'), { target: { files: [file] } });
    const validate = screen.getByRole('button', { name: 'Validate backup' }) as HTMLButtonElement;
    expect(validate.disabled).toBe(true);
    fireEvent.change(screen.getByLabelText('Restore key'), { target: { value: 'sample-setup-key' } });
    fireEvent.click(validate);
    expect(preview).toHaveBeenCalledWith(file, true, 'sample-setup-key');
    const submit = await screen.findByRole('button', { name: 'Confirm restore' });
    expect(screen.getByText('2 profiles · 3 chores · 4 completions')).toBeTruthy();
    expect(confirm).not.toHaveBeenCalled();
    fireEvent.click(submit);
    expect(confirm).toHaveBeenCalledWith('opaque-id', true, 'sample-setup-key');
    await screen.findByText('OpenChore is restoring the backup and restarting…');
  } finally {
    unmount();
    vi.restoreAllMocks();
  }
});
