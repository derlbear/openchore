import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { retryConnection, useServerUnavailable } from '../connection';
import styles from './ConnectionNotice.module.css';

export function ConnectionNotice() {
  const unavailable = useServerUnavailable();
  const [checking, setChecking] = useState(false);
  const { t } = useTranslation();
  if (!unavailable) return null;

  async function retry() {
    setChecking(true);
    try {
      await retryConnection();
    } finally {
      setChecking(false);
    }
  }

  return (
    <aside className={styles.notice}>
      <span role="status">{t('mobileApp.connectionLost')}</span>
      <button type="button" disabled={checking} onClick={retry}>{t('mobileApp.retry')}</button>
    </aside>
  );
}
