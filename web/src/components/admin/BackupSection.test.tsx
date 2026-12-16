// @vitest-environment jsdom
import { fireEvent, render, screen } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import i18n from '../../i18n';
import { backups } from '../../backupApi';
import { BackupSection, RestoreBackup } from './BackupSection';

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

it('lists saved ZIPs and previews a selected archive before confirmation', async () => {
  await i18n.changeLanguage('en');
  const manual = { name: 'manual-fixture.zip', kind: 'manual' as const, created_at: '2026-03-16T08:30:00Z', bytes: 1048576 };
  const automatic = { ...manual, name: 'automatic-fixture.zip', kind: 'automatic' as const };
  vi.spyOn(backups, 'list').mockResolvedValueOnce([automatic]).mockResolvedValue([manual, automatic]);
  vi.spyOn(backups, 'schedule').mockResolvedValue({ frequency: 'off', time: '03:00', keep_days: 30 });
  const save = vi.spyOn(backups, 'save').mockResolvedValue(undefined);
  const preview = vi.spyOn(backups, 'previewSaved').mockResolvedValue({
    id: 'opaque-id', created_at: manual.created_at, application: 'test',
    migrations: { upstream: 32, family: 4 }, users: 2, chores: 3, completions: 4,
  });
  const confirm = vi.spyOn(backups, 'confirm').mockResolvedValue(undefined);
  const remove = vi.spyOn(backups, 'delete').mockResolvedValue(undefined);
  vi.spyOn(window, 'confirm').mockReturnValue(false);
  const { unmount } = render(<BackupSection />);
  try {
    const download = await screen.findByRole('link', { name: 'Download automatic-fixture.zip' });
    expect(download.getAttribute('href')).toBe('/api/backup/saved/automatic-fixture.zip');
    expect(save).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Back up now' }));
    await screen.findByRole('link', { name: 'Download manual-fixture.zip' });
    expect(save).toHaveBeenCalledOnce();
    fireEvent.click(screen.getByRole('button', { name: 'Delete manual-fixture.zip' }));
    expect(remove).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Restore manual-fixture.zip' }));
    expect(preview).toHaveBeenCalledWith(manual.name);
    const restore = await screen.findByRole('button', { name: 'Confirm restore' });
    expect(confirm).not.toHaveBeenCalled();
    fireEvent.click(restore);
    expect(confirm).toHaveBeenCalledWith('opaque-id', false, '');
    await screen.findByText('OpenChore is restoring the backup and restarting…');
  } finally {
    unmount();
    vi.restoreAllMocks();
  }
});
