import { useEffect, useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../../api';
import type { Chore } from '../../types';
import ui from './ui.module.css';

type Rule = 'always' | 'regular' | 'vacation';
type Period = { start: string; end: string };
type Plan = { periods: Period[]; rules: Record<number, Rule> };
const setting = 'family_vacation';
const modes: Rule[] = ['always', 'regular', 'vacation'];

function shiftDate(date: string, days: number) {
  if (!date) return '';
  const parsed = new Date(`${date}T00:00:00Z`);
  parsed.setUTCDate(parsed.getUTCDate() + days);
  return parsed.toISOString().slice(0, 10);
}

export function VacationSection() {
  const { t } = useTranslation();
  const [chores, setChores] = useState<Chore[]>([]);
  const [plan, setPlan] = useState<Plan | null>(null);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<'loadFailed' | 'saveFailed' | 'saved'>();

  useEffect(() => {
    let active = true;
    Promise.all([api.admin.getSetting(setting), api.chores.list()]).then(([stored, tasks]) => {
      if (!active) return;
      const saved = stored.value ? JSON.parse(stored.value) as Plan : null;
      setPlan({ periods: saved?.periods ?? [], rules: saved?.rules ?? {} });
      setChores(tasks);
    }).catch(() => { if (active) setMessage('loadFailed'); });
    return () => { active = false; };
  }, []);

  const updatePeriod = (index: number, patch: Partial<Period>) => {
    setPlan(current => current && ({
      ...current, periods: current.periods.map((period, i) => i === index ? { ...period, ...patch } : period),
    }));
    setMessage(undefined);
  };

  async function save(event: FormEvent) {
    event.preventDefault();
    if (!plan) return;
    setBusy(true);
    setMessage(undefined);
    try {
      const rules = Object.fromEntries(chores.map(chore => [chore.id, plan.rules[chore.id]])
        .filter(([, mode]) => mode && mode !== 'always'));
      await api.admin.setSetting(setting, JSON.stringify({ ...plan, rules }));
      setMessage('saved');
    } catch {
      setMessage('saveFailed');
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className={ui.section}>
      <h3 className={ui.sectionTitle}>{t('vacation.title')}</h3>
      <p className={ui.help}>{t('vacation.description')}</p>
      {plan && <form className={ui.section} onSubmit={save}>
        {plan.periods.map((period, index) => (
          <div className={ui.formRow} key={index}>
            <label className={ui.field}>
              <span className={ui.label}>{t('vacation.start')}</span>
              <input className={ui.input} type="date" required value={shiftDate(period.start, -1)} max={shiftDate(period.end, -1) || undefined}
                onChange={event => updatePeriod(index, { start: shiftDate(event.target.value, 1) })} />
            </label>
            <label className={ui.field}>
              <span className={ui.label}>{t('vacation.end')}</span>
              <input className={ui.input} type="date" required value={period.end} min={period.start || undefined}
                onChange={event => updatePeriod(index, { end: event.target.value })} />
            </label>
            <div className={ui.actionsEnd}>
              <button type="button" className={ui.btnGhost}
                onClick={() => { setMessage(undefined); setPlan({ ...plan, periods: plan.periods.filter((_, i) => index !== i) }); }}>
                {t('vacation.remove')}
              </button>
            </div>
          </div>
        ))}
        <div className={ui.actionsEnd}>
          <button type="button" className={ui.btnGhost} onClick={() => {
            setMessage(undefined);
            setPlan({ ...plan, periods: [...plan.periods, { start: '', end: '' }] });
          }}>{t('vacation.add')}</button>
        </div>
        <details>
          <summary>{t('vacation.tasks')}</summary>
          <div className={ui.formRow}>
            {chores.map(chore => <label key={chore.id} className={ui.field}>
              <span className={ui.label}>{chore.title}</span>
              <select className={ui.input} value={plan.rules[chore.id] ?? 'always'} onChange={event => {
                setMessage(undefined);
                setPlan({ ...plan, rules: { ...plan.rules, [chore.id]: event.target.value as Rule } });
              }}>
                {modes.map(mode => <option key={mode} value={mode}>{t(`vacation.mode.${mode}`)}</option>)}
              </select>
            </label>)}
          </div>
        </details>
        <div className={ui.actionsEnd}>
          <button type="submit" className={ui.btnPrimary} disabled={busy}>{t('common.save')}</button>
        </div>
      </form>}
      {message && <p role={message === 'saved' ? 'status' : 'alert'}>{t(`vacation.${message}`)}</p>}
    </section>
  );
}
