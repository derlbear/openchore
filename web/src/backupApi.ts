export type BackupPreview = {
  id: string;
  created_at: string;
  application: string;
  migrations: { upstream: number; family: number };
  users: number;
  chores: number;
  completions: number;
};

export type BackupSchedule = {
  frequency: 'off' | 'daily' | 'weekly';
  time: string;
  keep_days: number;
};

export type SavedBackup = { name: string; created_at: string; bytes: number; kind: 'automatic' | 'manual' | 'before-restore' };

export class BackupError extends Error {
  readonly code: string;
  constructor(code: string) {
    super(code);
    this.code = code;
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`/api${path}`, { credentials: 'same-origin', cache: 'no-store', ...init });
  if (!res.ok) {
    const body = await res.json().catch(() => null);
    throw new BackupError(body?.code ?? (res.status === 413 ? 'limit' : 'error'));
  }
  return res.status === 204 ? undefined as T : res.json();
}

const setupPath = (setup: boolean) => setup ? '/setup/restore' : '/backup';
const savedPath = (name: string) => `/backup/saved/${encodeURIComponent(name)}`;
const json = (body: unknown, key?: string): RequestInit => ({
  method: 'POST',
  body: JSON.stringify(body),
  headers: { 'Content-Type': 'application/json', ...(key ? { 'X-OpenChore-Restore-Key': key } : {}) },
});

export const backups = {
  preview: (file: File, setup: boolean, key: string) => request<BackupPreview>(`${setupPath(setup)}/preview`, {
    method: 'POST', body: file,
    headers: { 'Content-Type': 'application/zip', ...(setup ? { 'X-OpenChore-Restore-Key': key } : {}) },
  }),
  confirm: (id: string, setup: boolean, key: string) => request(`${setupPath(setup)}/confirm`, json({ id, confirm: true }, setup ? key : undefined)),
  status: (id: string) => request<{ state: 'pending' | 'done' | 'failed' }>('/backup/status', { headers: { 'X-OpenChore-Restore-ID': id } }),
  list: () => request<SavedBackup[]>('/backup/saved'),
  save: () => request<void>('/backup/saved', { method: 'POST' }),
  downloadURL: (name: string) => `/api${savedPath(name)}`,
  previewSaved: (name: string) => request<BackupPreview>(`${savedPath(name)}/preview`, { method: 'POST' }),
  delete: (name: string) => request<void>(savedPath(name), { method: 'DELETE' }),
  schedule: () => request<BackupSchedule>('/backup/schedule'),
  saveSchedule: (schedule: BackupSchedule) => request<BackupSchedule>('/backup/schedule', { ...json(schedule), method: 'PUT' }),
};
