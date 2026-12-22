import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { backups } from '../../backupApi';
import { CONNECTION_RETRIED_EVENT } from '../../connection';
import ui from './ui.module.css';
import styles from './HouseholdOverview.module.css';

export function HouseholdOverview({ pending, backdated }: { pending: number | null; backdated: number | null }) {
  const { t, i18n } = useTranslation();
  const [backup, setBackup] = useState<{ date: string | null } | 'unavailable' | null>(null);

  useEffect(() => {
    let active = true;
    const load = () => {
      backups.list().then(entries => {
        if (active) setBackup({ date: entries[0]?.created_at ?? null });
      }).catch(() => { if (active) setBackup('unavailable'); });
    };
    load();
    window.addEventListener(CONNECTION_RETRIED_EVENT, load);
    return () => { active = false; window.removeEventListener(CONNECTION_RETRIED_EVENT, load); };
  }, []);

  const latest = backup === null ? t('mobileApp.overview.loading')
    : backup === 'unavailable' ? t('mobileApp.overview.unavailable')
    : backup.date ? <time dateTime={backup.date}>{new Date(backup.date).toLocaleString(i18n.resolvedLanguage)}</time>
    : t('mobileApp.overview.noBackup');
  return (
    <section className={ui.card} aria-labelledby="household-overview">
      <h3 id="household-overview" className={ui.sectionTitle}>{t('mobileApp.overview.title')}</h3>
      <dl className={`${ui.formRow} ${styles.metrics}`}>
        <div>
          <dt>{t('mobileApp.overview.pending')}</dt>
          <dd>{pending ?? t('mobileApp.overview.unavailable')}</dd>
        </div>
        <div>
          <dt>{t('mobileApp.overview.backdated')}</dt>
          <dd>{backdated ?? t('mobileApp.overview.unavailable')}</dd>
        </div>
        <div>
          <dt>{t('mobileApp.overview.backup')}</dt>
          <dd>{latest}</dd>
        </div>
      </dl>
    </section>
  );
}
