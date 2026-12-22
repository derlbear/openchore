import { useTranslation } from 'react-i18next';
import { Icon } from '../../design';
import type { PetPointsAccount, Reward } from '../../types';
import { rewardPrice } from './rewardAvailability';
import s from './kid.module.css';

export function PetPointsBadge({ amount, compact = false }: { amount: number; compact?: boolean }) {
  const { t, i18n } = useTranslation();
  const label = t('petPoints.amount', { count: amount });
  return (
    <span className={s.petPoints} role={compact ? 'img' : undefined} aria-label={compact ? label : undefined}>
      <Icon name="paw" size={18} />
      {compact ? <span aria-hidden>{amount.toLocaleString(i18n.language)}</span> : label}
    </span>
  );
}

export function RewardPrice({ reward, confirm = false }: { reward: Reward; confirm?: boolean }) {
  const { t } = useTranslation();
  if (reward.uses_pet_points) {
    return <>{confirm && t('kid.rewards.redeem')} <PetPointsBadge amount={reward.effective_cost} compact={confirm} /></>;
  }
  return confirm
    ? reward.pet_unlock ? t('petAchievements.confirm') : t('kid.farm.pick.confirm', { count: reward.effective_cost })
    : rewardPrice(reward, t);
}

export function PetPointsHistory({ account }: { account: PetPointsAccount }) {
  const { t, i18n } = useTranslation();
  return (
    <section className={s.petWallet} aria-label={t('petPoints.title')}>
      <PetPointsBadge amount={account.balance} />
      <details>
        <summary>{t('petPoints.history')}</summary>
        {account.history.length === 0 ? <p>{t('petPoints.empty')}</p> : (
          <ul className={s.historyList}>
            {account.history.map(entry => (
              <li key={entry.id} className={s.petPointsEntry}>
                <span>{entry.label === 'Wash my animal' && (entry.reason === 'redeem' || entry.reason === 'refund') ? t('petPoints.wash') : entry.label}<small>{t(`petPoints.reasons.${entry.reason}`)}</small></span>
                <time dateTime={entry.created_at}>{new Date(entry.created_at).toLocaleDateString(i18n.language)}</time>
                <span>{entry.amount > 0 ? '+' : ''}{entry.amount}</span>
              </li>
            ))}
          </ul>
        )}
      </details>
    </section>
  );
}
