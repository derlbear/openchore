import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../../api';
import type { FamilyAssignment, FamilyTaskPlan, User } from '../../types';
import ui from './ui.module.css';

const modes = ['individual', 'fcfs', 'joint'] as const;

export function FamilyTaskPlans({ choreId, users }: { choreId: number; users: User[] }) {
  const { t, i18n } = useTranslation();
  const [plans, setPlans] = useState<FamilyTaskPlan[]>([]);
  const [open, setOpen] = useState(false);
  const [mode, setMode] = useState<FamilyAssignment>('individual');
  const [weeks, setWeeks] = useState(1);
  const [first, setFirst] = useState(0);
  const [last, setLast] = useState(6);
  const [target, setTarget] = useState(1);
  const [anchor, setAnchor] = useState('');
  const [activeFrom, setActiveFrom] = useState('');
  const [members, setMembers] = useState<Record<number, number>>({});
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(false);
  const kids = users.filter(u => u.role === 'child');
  const load = useCallback(async () => setPlans(await api.chores.familyPlans(choreId)), [choreId]);
  useEffect(() => { load().catch(() => setError(true)); }, [load]);
  const offsetLabel = (index: number, cycle = weeks) => {
    const weekday = new Intl.DateTimeFormat(i18n.language, { weekday: 'long', timeZone: 'UTC' })
      .format(new Date(Date.UTC(2026, 0, 5 + index)));
    if (index < 7 && cycle <= 1) return weekday;
    return t('familyTasks.weekday', { week: Math.floor(index / 7) + 1, weekday });
  };
  const save = async () => {
    setBusy(true);
    setError(false);
    try {
      await api.chores.createFamilyPlan(choreId, {
        mode, weeks, anchor: anchor || undefined, active_from: activeFrom || undefined, first_day: first, last_day: last, target,
        members: Object.entries(members).map(([id, points]) => ({ user_id: Number(id), points })),
      });
      setOpen(false);
      setMembers({});
      await load();
    } catch { setError(true); }
    finally { setBusy(false); }
  };
  const retire = async (id: number) => {
    if (!window.confirm(t('familyTasks.retireConfirm'))) return;
    setError(false);
    try { await api.chores.retireFamilyPlan(choreId, id); await load(); }
    catch { setError(true); }
  };
  return (
    <div className={ui.inset}>
      <div className={ui.sectionHead}>
        <h4 className={ui.sectionTitle}>{t('familyTasks.plans')}</h4>
        <button type="button" className={ui.btnGhost} aria-expanded={open} onClick={() => setOpen(!open)}>
          {t(open ? 'familyTasks.close' : 'familyTasks.add')}
        </button>
      </div>
      {open && <>
        <label className={ui.field}><span className={ui.label}>{t('familyTasks.assignment')}</span>
          <select className={ui.input} value={mode} onChange={e => setMode(e.target.value as FamilyAssignment)}>
            {modes.map(m => <option value={m} key={m}>{t(`familyTasks.modes.${m}`)}</option>)}
          </select>
        </label>
        <label className={ui.field}><span className={ui.label}>{t('familyTasks.repeat')}</span>
          <select className={ui.input} value={weeks} onChange={e => {
            const count = Number(e.target.value);
            setWeeks(count); setFirst(0); setLast(count ? count * 7 - 1 : 0); setAnchor('');
          }}>
            {[0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12].map(n => (
              <option value={n} key={n}>{n === 0 ? t('familyTasks.daily') : t('familyTasks.weeks', { count: n })}</option>
            ))}
          </select>
        </label>
        {weeks > 0 && <>
          {weeks > 1 && <label className={ui.field}><span className={ui.label}>{t('familyTasks.anchor')}</span>
            <input className={ui.input} type="date" value={anchor} onChange={e => setAnchor(e.target.value)} />
          </label>}
          <label className={ui.field}><span className={ui.label}>{t('familyTasks.first')}</span>
            <select className={ui.input} value={first} onChange={e => { const day = Number(e.target.value); setFirst(day); setLast(Math.max(last, day)); }}>
              {Array.from({ length: weeks * 7 }, (_, n) => <option key={n} value={n}>{offsetLabel(n)}</option>)}
            </select>
          </label>
          <label className={ui.field}><span className={ui.label}>{t('familyTasks.last')}</span>
            <select className={ui.input} value={last} onChange={e => setLast(Number(e.target.value))}>
              {Array.from({ length: weeks * 7 - first }, (_, i) => <option key={i} value={first + i}>{offsetLabel(first + i)}</option>)}
            </select>
          </label>
        </>}
        <label className={ui.field}><span className={ui.label}>{t('familyTasks.target')}</span>
          <input className={ui.input} type="number" min={1} max={20} value={target || ''} onChange={e => setTarget(Number(e.target.value))} />
        </label>
        <label className={ui.field}><span className={ui.label}>{t('familyTasks.activeFrom')}</span>
          <input className={ui.input} type="date" value={activeFrom} onChange={e => setActiveFrom(e.target.value)} />
        </label>
        <fieldset className={ui.field}>
          <legend className={ui.label}>{t('familyTasks.members')}</legend>
          {kids.map(kid => <div key={kid.id}>
            <label>
              <input type="checkbox" checked={kid.id in members} onChange={e => {
                const next = { ...members };
                if (e.target.checked) next[kid.id] = 0;
                else delete next[kid.id];
                setMembers(next);
              }} /> {kid.name}
            </label>
            {kid.id in members && <label>{' '}{t('familyTasks.points')}
              <input className={ui.input} type="number" min={0} max={100000} value={members[kid.id]}
                onChange={e => setMembers({ ...members, [kid.id]: Number(e.target.value) })} />
            </label>}
          </div>)}
        </fieldset>
        <button type="button" className={ui.btnPrimary} onClick={save} disabled={busy || target < 1 || target > 20 || Object.keys(members).length < (mode === 'individual' ? 1 : 2)}>
          {t('familyTasks.save')}
        </button>
      </>}
      {error && <p role="alert">{t('familyTasks.error')}</p>}
      <ul>
        {plans.map(plan => <li key={plan.id}>
          {t(`familyTasks.modes.${plan.mode}`)} · {plan.weeks === 0 ? t('familyTasks.daily') : t('familyTasks.weeks', { count: plan.weeks })} · {t('familyTasks.targetValue', { count: plan.target })}
          {plan.weeks > 0 && <> · {offsetLabel(plan.first_day, plan.weeks)} – {offsetLabel(plan.last_day, plan.weeks)}</>}
          {' · '}{plan.members.map(m => `${kids.find(k => k.id === m.user_id)?.name ?? m.user_id} (${m.points})`).join(', ')}
          {' · '}{plan.retired_on ? t('familyTasks.retired', { date: plan.retired_on }) :
            <button type="button" className={ui.btnGhost} onClick={() => retire(plan.id)}>{t('familyTasks.retire')}</button>}
        </li>)}
      </ul>
    </div>
  );
}
