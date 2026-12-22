import { useId, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Archive, CalendarDays, FileText, Home, Monitor, PawPrint, Plug } from 'lucide-react';
import ui from './ui.module.css';
import styles from './SettingsTab.module.css';

const sectionsList = [
  ['general', Home], ['tablet', Monitor], ['tasks', CalendarDays],
  ['farm', PawPrint], ['integrations', Plug], ['config', FileText], ['backup', Archive],
] as const;
type Section = typeof sectionsList[number][0];

export function SettingsNavigation({ sections }: { sections: Record<Section, ReactNode> }) {
  const { t } = useTranslation();
  const [selected, setSelected] = useState<Section>('general');
  const id = useId();
  return (
    <div className={styles.columns}>
      <div role="group" aria-label={t('settingsNavigation.label')} className={styles.menu}>
        {sectionsList.map(([key, Icon]) => (
          <button key={key} type="button" className={ui.btnGhost} aria-current={selected === key ? 'true' : undefined}
            id={`${id}-${key}-button`} aria-controls={`${id}-${key}`} onClick={() => setSelected(key)}>
            <Icon size={18} aria-hidden /> {t(`settingsNavigation.${key}`)}
          </button>
        ))}
      </div>
      <div>
        {sectionsList.map(([key]) => (
          <div role="region" key={key} hidden={selected !== key} id={`${id}-${key}`} aria-labelledby={`${id}-${key}-button`}>
            <div className={ui.cardStack}>{sections[key]}</div>
          </div>
        ))}
      </div>
    </div>
  );
}
