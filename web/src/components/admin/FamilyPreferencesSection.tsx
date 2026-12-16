import { useEffect, useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { useFamilyPreferences, type FamilyPreferences } from '../../FamilyPreferences';
import { FormMessage, type Msg } from './FormMessage';
import ui from './ui.module.css';

const timeouts = [0, 15, 20, 30, 60, 120, 300];
const modes = ['auto', 'light', 'dark', 'system', 'time'] as const;
const backdateDays = [0, 1, 2, 3, 7];

export function FamilyPreferencesSection() {
  const { t } = useTranslation();
  const { preferences, save } = useFamilyPreferences();
  const [draft, setDraft] = useState(preferences);
  const [saving, setSaving] = useState(false);
  const [message, setMessage] = useState<Msg>(null);
  useEffect(() => setDraft(preferences), [preferences]);

  async function submit(event: FormEvent) {
    event.preventDefault();
    setSaving(true);
    try {
      await save(draft);
      setMessage({ type: 'success', text: t('familyTablet.saved') });
    } catch {
      setMessage({ type: 'error', text: t('familyTablet.saveFailed') });
    } finally {
      setSaving(false);
    }
  }

  return (
    <form className={`${ui.card} ${ui.section}`} onSubmit={submit}>
      <h3 className={ui.sectionTitle}>{t('familyTablet.title')}</h3>
      <div className={ui.formRow}>
        <label className={ui.field}>
          <span className={ui.label}>{t('familyTablet.idle')}</span>
          <select className={ui.input} value={draft.idle_seconds} onChange={event => setDraft({ ...draft, idle_seconds: Number(event.target.value) })}>
            {timeouts.map(seconds => <option key={seconds} value={seconds}>{t(`familyTablet.timeout.${seconds}`)}</option>)}
          </select>
        </label>
        <label className={ui.field}>
          <span className={ui.label}>{t('familyTablet.color')}</span>
          <select className={ui.input} value={draft.color_mode} onChange={event => setDraft({ ...draft, color_mode: event.target.value as FamilyPreferences['color_mode'] })}>
            {modes.map(mode => <option key={mode} value={mode}>{t(`familyTablet.mode.${mode}`)}</option>)}
          </select>
        </label>
        <label className={ui.field}>
          <span className={ui.label}>{t('familyTablet.backdate')}</span>
          <select className={ui.input} value={draft.backdate_days} onChange={event => setDraft({ ...draft, backdate_days: Number(event.target.value) })}>
            {backdateDays.map(days => <option key={days} value={days}>{t('familyTablet.backdateDays', { count: days })}</option>)}
          </select>
        </label>
      </div>
      <button type="submit" className={ui.btnPrimary} disabled={saving}>{t('common.save')}</button>
      <FormMessage msg={message} />
    </form>
  );
}
