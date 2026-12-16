import { useEffect, useId, useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { backups, BackupError, type BackupPreview, type BackupSchedule, type SavedBackup } from '../../backupApi';
import ui from './ui.module.css';

const prefix = 'backup';

function errorCode(e: unknown) {
  return e instanceof BackupError ? e.code : 'error';
}

export function RestoreBackup({ setup = false }: { setup?: boolean }) {
  const { t, i18n } = useTranslation();
  const [file, setFile] = useState<File | null>(null);
  const [key, setKey] = useState('');
  const [preview, setPreview] = useState<BackupPreview | null>(null);
  const [working, setWorking] = useState(false);
  const [running, setRunning] = useState('');
  const [error, setError] = useState('');
  const setupKeyId = useId();

  useEffect(() => {
    if (!running) return;
    let active = true;
    let timer: ReturnType<typeof setTimeout>;
    const deadline = Date.now() + 10 * 60_000;
    const poll = async () => {
      try {
        const status = await backups.status(running);
        if (!active) return;
        if (status.state === 'done') {
          window.location.assign('/');
          return;
        }
        if (status.state === 'failed') {
          setRunning('');
          setError('failed');
          return;
        }
      } catch {
        // The worker is unavailable while the offline restore runs.
      }
      if (!active) return;
      if (Date.now() >= deadline) {
        setError('waiting');
        return;
      }
      timer = setTimeout(poll, 1800);
    };
    timer = setTimeout(poll, 1000);
    return () => { active = false; clearTimeout(timer); };
  }, [running]);

  const inspect = async () => {
    if (!file) return;
    setWorking(true);
    setError('');
    setPreview(null);
    try {
      setPreview(await backups.preview(file, setup, key));
    } catch (e) {
      setError(errorCode(e));
    } finally {
      setWorking(false);
    }
  };
  const restore = async () => {
    if (!preview) return;
    setWorking(true);
    setError('');
    try {
      await backups.confirm(preview.id, setup, key);
      setRunning(preview.id);
      setKey('');
      setPreview(null);
    } catch (e) {
      setError(errorCode(e));
    } finally {
      setWorking(false);
    }
  };
  const disabled = working || !!running;
  return (
    <div className={ui.section}>
      <h4 className={ui.sectionTitle}>{t(`${prefix}.restore`)}</h4>
      {setup && (
        <div className={ui.field}>
          <label className={ui.label} htmlFor={setupKeyId}>{t(`${prefix}.setupKey`)}</label>
          <input id={setupKeyId} aria-describedby={`${setupKeyId}-help`} className={ui.input} type="password" autoComplete="off" disabled={disabled} value={key}
            onChange={event => { setKey(event.target.value); setPreview(null); }} />
          <span id={`${setupKeyId}-help`} className={ui.help}>{t(`${prefix}.setupHelp`)}</span>
        </div>
      )}
      <label className={ui.field}>
        <span className={ui.label}>{t(`${prefix}.file`)}</span>
        <input className={ui.input} type="file" accept=".zip,application/zip" disabled={disabled}
          onChange={event => { setFile(event.target.files?.[0] ?? null); setPreview(null); setError(''); }} />
      </label>
      <div className={ui.actionsEnd}>
        <button type="button" className={ui.btnGhost} disabled={disabled || !file || (setup && !key)} onClick={inspect}>
          {t(`${prefix}.preview`)}
        </button>
      </div>
      {preview && (
        <div className={ui.section}>
          <p>{t(`${prefix}.created`, { date: new Date(preview.created_at).toLocaleString(i18n.language), version: preview.application })}</p>
          <p>{t(`${prefix}.counts`, { users: preview.users, chores: preview.chores, completions: preview.completions })}</p>
          <p className={ui.help}>{t(`${prefix}.schema`, preview.migrations)}</p>
          <p className={ui.help}>{t(`${prefix}.replace`)}</p>
          <div className={ui.actionsEnd}>
            <button type="button" className={ui.btnDanger} disabled={disabled} onClick={restore}>{t(`${prefix}.confirm`)}</button>
          </div>
        </div>
      )}
      {working && <p role="status">{t(`${prefix}.working`)}</p>}
      {running && <p role="status">{t(`${prefix}.restarting`)}</p>}
      {error && <p role="alert">{t(`${prefix}.errors.${error}`, { defaultValue: t(`${prefix}.errors.error`) })}</p>}
    </div>
  );
}

export function BackupSection() {
  const { t, i18n } = useTranslation();
  const [saved, setSaved] = useState<SavedBackup[]>([]);
  const [schedule, setSchedule] = useState<BackupSchedule | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState('');
  useEffect(() => {
    let active = true;
    Promise.all([backups.list(), backups.schedule()]).then(([list, config]) => {
      if (active) { setSaved(list); setSchedule(config); }
    }).catch(e => { if (active) setError(errorCode(e)); });
    return () => { active = false; };
  }, []);

  const save = async (e: FormEvent) => {
    e.preventDefault();
    if (!schedule) return;
    setNotice('');
    setError('');
    setBusy(true);
    try {
      setSchedule(await backups.saveSchedule(schedule));
      setNotice(t(`${prefix}.saved`));
    } catch (e) {
      setError(errorCode(e));
    } finally {
      setBusy(false);
    }
  };

  const remove = async (name: string) => {
    if (!window.confirm(t(`${prefix}.deleteConfirm`, { name }))) return;
    setBusy(true);
    setError('');
    try {
      await backups.delete(name);
      setSaved(list => list.filter(entry => entry.name !== name));
    } catch (e) {
      setError(errorCode(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <section className={`${ui.card} ${ui.section}`}>
      <h3 className={ui.sectionTitle}>{t(`${prefix}.title`)}</h3>
      <p className={ui.sectionDesc}>{t(`${prefix}.confidential`)}</p>
      <div className={ui.actionsEnd}>
        <a className={ui.btnPrimary} href="/api/backup/download" download>{t(`${prefix}.download`)}</a>
      </div>
      <RestoreBackup />
      <h4 className={ui.sectionTitle}>{t(`${prefix}.automatic`)}</h4>
      {schedule && (
        <form className={ui.section} onSubmit={save}>
          <label className={ui.field}>
            <span className={ui.label}>{t(`${prefix}.frequency`)}</span>
            <select className={ui.input} value={schedule.frequency} disabled={busy}
              onChange={e => setSchedule({ ...schedule, frequency: e.target.value as BackupSchedule['frequency'] })}>
              {(['off', 'daily', 'weekly'] as const).map(f => <option key={f} value={f}>{t(`${prefix}.frequencies.${f}`)}</option>)}
            </select>
          </label>
          {schedule.frequency !== 'off' && <>
            <label className={ui.field}>
              <span className={ui.label}>{t(`${prefix}.time`)}</span>
              <input className={ui.input} type="time" required value={schedule.time} onChange={e => setSchedule({ ...schedule, time: e.target.value })} />
            </label>
            <label className={ui.field}>
              <span className={ui.label}>{t(`${prefix}.retention`)}</span>
              <input className={ui.input} type="number" min={1} max={365} required value={schedule.keep_days || ''}
                onChange={e => setSchedule({ ...schedule, keep_days: Number(e.target.value) })} />
            </label>
          </>}
          <div className={ui.actionsEnd}><button type="submit" className={ui.btnPrimary} disabled={busy}>{t(`${prefix}.save`)}</button></div>
        </form>
      )}
      <h4 className={ui.sectionTitle}>{t(`${prefix}.stored`)}</h4>
      {saved.length === 0 ? <p className={ui.help}>{t(`${prefix}.empty`)}</p> : (
        <ul>
          {saved.map(entry => (
            <li key={entry.name}>
              <a href={`/api/backup/saved/${encodeURIComponent(entry.name)}`} download>{entry.name}</a>
              {' · '}{new Date(entry.created_at).toLocaleString(i18n.language)}
              {' · '}{(entry.bytes / (1024 * 1024)).toLocaleString(i18n.language, { maximumFractionDigits: 1 })} MiB
              <button type="button" className={ui.btnGhost} disabled={busy} onClick={() => remove(entry.name)}>{t(`${prefix}.delete`)}</button>
            </li>
          ))}
        </ul>
      )}
      {error && <p role="alert">{t(`${prefix}.errors.${error}`, { defaultValue: t(`${prefix}.errors.error`) })}</p>}
      {notice && <p role="status">{notice}</p>}
    </section>
  );
}
