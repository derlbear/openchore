import { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import clsx from 'clsx';
import { Download } from 'lucide-react';
import { api, APIError, type ConfigImportMode, type ConfigImportPreview } from '../../api';
import ui from './ui.module.css';

const SECTIONS = ['users', 'chores', 'rewards', 'streak_rewards', 'farm', 'settings'] as const;
const STATUSES = ['new', 'changed', 'unchanged', 'conflict'] as const;
const MAX_FILE_BYTES = 256 * 1024;
const key = 'admin.exportConfig';

export function ExportConfigSection() {
  const { t } = useTranslation();
  const [selected, setSelected] = useState<Set<string>>(new Set(SECTIONS));
  const [mode, setMode] = useState<ConfigImportMode>('update');
  const [yaml, setYaml] = useState('');
  const [file, setFile] = useState<File | null>(null);
  const [preview, setPreview] = useState<ConfigImportPreview | null>(null);
  const [busy, setBusy] = useState<'export' | 'preview' | 'confirm' | null>(null);
  const [error, setError] = useState('');
  const [success, setSuccess] = useState(false);
  const fileInput = useRef<HTMLInputElement>(null);

  const resetPreview = () => {
    setPreview(null);
    setError('');
    setSuccess(false);
  };
  const toggle = (id: string) => {
    setSelected(current => {
      const next = new Set(current);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
    resetPreview();
  };

  const handleExport = async () => {
    setBusy('export');
    setError('');
    try {
      const blob = await api.admin.exportConfig(Array.from(selected));
      const url = URL.createObjectURL(blob);
      const link = document.createElement('a');
      link.href = url;
      link.download = 'config.yaml';
      link.click();
      URL.revokeObjectURL(url);
    } catch {
      setError(t(`${key}.errors.export_failed`));
    } finally {
      setBusy(null);
    }
  };

  const handleImport = async (action: 'preview' | 'confirm') => {
    const token = preview?.token;
    resetPreview();
    setBusy(action);
    try {
      if (file && file.size > MAX_FILE_BYTES) {
        setError(t(`${key}.errors.too_large`));
        return;
      }
      const content = file ? await file.text() : yaml;
      if (new TextEncoder().encode(content).length > MAX_FILE_BYTES) {
        setError(t(`${key}.errors.too_large`));
        return;
      }
      const input = { yaml: content, sections: Array.from(selected), mode };
      if (action === 'confirm' && token) {
        await api.admin.confirmConfigImport(input, token);
        setSuccess(true);
        setFile(null);
        setYaml('');
        if (fileInput.current) fileInput.current.value = '';
      } else {
        setPreview(await api.admin.previewConfigImport(input));
      }
    } catch (e) {
      const path = e instanceof APIError && typeof e.data?.path === 'string' ? e.data.path : '';
      const code = e instanceof APIError && typeof e.data?.code === 'string' ? e.data.code : 'import_failed';
      const message = t(`${key}.errors.${code}`, { defaultValue: t(`${key}.errors.import_failed`) });
      setError(path ? `${path} · ${message}` : message);
    } finally {
      setBusy(null);
    }
  };

  const counts = STATUSES.map(status => preview?.changes.filter(change => change.status === status).length ?? 0);
  const canConfirm = !!preview?.token && preview.changes.length > 0;
  return (
    <section className={clsx(ui.card, ui.section)}>
      <h3 className={ui.sectionTitle}>{t(`${key}.title`)}</h3>
      <p className={ui.sectionDesc}>{t(`${key}.description`)}</p>
      <fieldset className={ui.chips} disabled={!!busy} style={{ border: 0, padding: 0, margin: 0 }}>
        <legend className={ui.label}>{t(`${key}.sectionsLabel`)}</legend>
        {SECTIONS.map(id => (
          <label key={id} className={ui.checkChip}>
            <input type="checkbox" checked={selected.has(id)} onChange={() => toggle(id)} />
            {t(`${key}.sections.${id}`)}
          </label>
        ))}
      </fieldset>
      <div className={ui.actionsEnd}>
        <button type="button" className={ui.btnGhost} onClick={handleExport} disabled={!!busy || selected.size === 0}>
          <Download aria-hidden /> {t(`${key}.${busy === 'export' ? 'exporting' : 'download'}`)}
        </button>
      </div>
      <label className={ui.field}>
        <span className={ui.label}>{t(`${key}.file`)}</span>
        <input ref={fileInput} className={ui.input} type="file" accept=".yaml,.yml,application/yaml,text/yaml"
          disabled={!!busy} onChange={event => {
            setFile(event.target.files?.[0] ?? null);
            resetPreview();
          }} />
      </label>
      {!file && (
        <label className={ui.field}>
          <span className={ui.label}>{t(`${key}.paste`)}</span>
          <textarea className={ui.input} rows={6} value={yaml} spellCheck={false} autoComplete="off" disabled={!!busy}
            onChange={event => { setYaml(event.target.value); resetPreview(); }} />
        </label>
      )}
      <label className={ui.field}>
        <span className={ui.label}>{t(`${key}.mode`)}</span>
        <select className={ui.input} value={mode} disabled={!!busy}
          onChange={event => { setMode(event.target.value === 'add' ? 'add' : 'update'); resetPreview(); }}>
          <option value="update">{t(`${key}.modes.update`)}</option>
          <option value="add">{t(`${key}.modes.add`)}</option>
        </select>
      </label>
      <div className={ui.actionsEnd}>
        <button type="button" className={ui.btnPrimary} disabled={!!busy || selected.size === 0 || (!file && !yaml.trim())}
          onClick={() => handleImport('preview')}>
          {t(`${key}.${busy === 'preview' ? 'checking' : 'preview'}`)}
        </button>
      </div>
      {preview && (
        <section aria-label={t(`${key}.preview`)}>
          <p role="status">{STATUSES.map((status, i) => t(`${key}.count`, { count: counts[i], status: t(`${key}.status.${status}`) })).join(' · ')}</p>
          {STATUSES.map(status => {
            const changes = preview.changes.filter(change => change.status === status);
            if (!changes.length) return null;
            return (
              <details key={status} open={status === 'conflict' || undefined}>
                <summary>{t(`${key}.status.${status}`)}</summary>
                <ul>
                  {changes.map(change => (
                    <li key={change.path}>
                      <code>{change.path}</code>
                      {change.code && <> · {t(`${key}.errors.${change.code}`)}</>}
                    </li>
                  ))}
                </ul>
              </details>
            );
          })}
          {canConfirm && <p className={ui.help}>{t(`${key}.backup`)}</p>}
        </section>
      )}
      {(canConfirm || busy === 'confirm') && (
        <div className={ui.actionsEnd}>
          <button type="button" className={ui.btnPrimary} disabled={!!busy} onClick={() => handleImport('confirm')}>
            {t(`${key}.${busy === 'confirm' ? 'importing' : 'confirm'}`)}
          </button>
        </div>
      )}
      {error && <p className={ui.help} role="alert">{error}</p>}
      {success && <p role="status">{t(`${key}.success`)}</p>}
    </section>
  );
}
