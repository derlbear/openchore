import type { TFunction } from 'i18next';
import type { PetUnlock, Reward } from '../../types';

export function petUnlockHint(unlock: PetUnlock | undefined, t: TFunction): string | undefined {
  if (unlock?.tasks) return t('petAchievements.tasks', { count: unlock.tasks });
  if (unlock?.streak_days) return t('petAchievements.streak', { count: unlock.streak_days });
  return undefined;
}

export function rewardWindowHint(reward: Pick<Reward, 'next_available_at'>, language: string, t: TFunction): string | undefined {
  if (!reward.next_available_at) return undefined;
  const date = new Date(reward.next_available_at).toLocaleDateString(language, { dateStyle: 'full' });
  return t('rewardLimits.opens', { date });
}

export function rewardPrice(reward: Reward, t: TFunction): string {
  return reward.pet_unlock ? t('petAchievements.free') : t('kid.rewards.cost', { count: reward.effective_cost });
}

export function rewardBalance(reward: Reward, points: number, petPoints?: number): number | undefined {
  return reward.uses_pet_points ? petPoints : points;
}

export function rewardName(reward: Reward, t: TFunction): string {
  return reward.pet_action === 'wash' && reward.name === 'Wash my animal' ? t('petPoints.wash') : reward.name;
}
