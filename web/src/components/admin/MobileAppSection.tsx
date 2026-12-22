import { lazy, Suspense, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { installMobileApp, profilePickerURL, useMobileInstall } from '../../mobileInstall';
import ui from './ui.module.css';

const QRCodeSVG = lazy(() => import('qrcode.react').then(m => ({ default: m.QRCodeSVG })));

export function MobileAppSection() {
  const { t } = useTranslation();
  const canInstall = useMobileInstall();
  const [showQR, setShowQR] = useState(false);
  const url = profilePickerURL(window.location.origin);

  return (
    <section className={ui.section}>
      <h3 className={ui.sectionTitle}>{t('mobileApp.title')}</h3>
      <p className={ui.help}>{t('mobileApp.instructions')}</p>
      {window.location.protocol !== 'https:' && <p className={ui.help}>{t('mobileApp.httpsHelp')}</p>}
      <div className={ui.actionsEnd}>
        {canInstall && <button type="button" className={ui.btnGhost} onClick={() => installMobileApp().catch(() => {})}>
          {t('mobileApp.install')}
        </button>}
        <button type="button" className={ui.btnGhost} aria-expanded={showQR} onClick={() => setShowQR(value => !value)}>
          {t(showQR ? 'mobileApp.hideQR' : 'mobileApp.showQR')}
        </button>
      </div>
      {showQR && <div>
        <Suspense fallback={null}><QRCodeSVG value={url} size={192} marginSize={4} title={t('mobileApp.qrLabel')} /></Suspense>
        <p><a className={ui.code} href={url}>{url}</a></p>
      </div>}
    </section>
  );
}
