// @vitest-environment jsdom
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import i18n from '../../i18n';
import { api } from '../../api';
import { ExportConfigSection } from './ExportConfigSection';

it('requires a new preview when the import options change', async () => {
  await i18n.changeLanguage('en');
  const preview = vi.spyOn(api.admin, 'previewConfigImport').mockResolvedValue({
    token: 'preview-token', changes: [{ path: 'farm.mode', status: 'changed' }],
  });
  const confirm = vi.spyOn(api.admin, 'confirmConfigImport').mockResolvedValue({ changes: [] });
  const { unmount } = render(<ExportConfigSection />);
  try {
    const yaml = 'farm:\n  mode: separate\n';
    fireEvent.change(screen.getByLabelText('Or paste YAML text'), { target: { value: yaml } });
    expect(screen.queryByRole('button', { name: 'Confirm and run import' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Check import preview' }));
    await screen.findByRole('button', { name: 'Confirm and run import' });
    expect(preview).toHaveBeenLastCalledWith(expect.objectContaining({ yaml, mode: 'update' }));
    expect(confirm).not.toHaveBeenCalled();

    fireEvent.change(screen.getByLabelText('Import mode'), { target: { value: 'add' } });
    expect(screen.queryByRole('button', { name: 'Confirm and run import' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Check import preview' }));
    fireEvent.click(await screen.findByRole('button', { name: 'Confirm and run import' }));
    await waitFor(() => expect(confirm).toHaveBeenCalledWith(
      expect.objectContaining({ yaml, mode: 'add' }), 'preview-token',
    ));
    await screen.findByText('Configuration imported. The backup is stored next to the database.');
  } finally {
    unmount();
    vi.restoreAllMocks();
  }
});
