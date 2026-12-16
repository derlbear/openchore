import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../../api';
import type { FamilyTaskAction, FamilyTaskReview } from '../../types';
import ui from './ui.module.css';

export function FamilyTaskReviews({ reviews, onChanged }: { reviews: FamilyTaskReview[]; onChanged: () => void }) {
  const { t } = useTranslation();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState(false);
  const act = async (item: FamilyTaskReview, action: FamilyTaskAction['action'], memberId?: number) => {
    if (action === 'undo' && !window.confirm(t('familyTasks.undoConfirm'))) return;
    setPending(true);
    setError(false);
    try {
      const schedule = action === 'confirm' ? item.members.find(m => m.user_id === memberId)?.schedule_id : item.members[0].schedule_id;
      if (!schedule) return;
      await api.chores.familyAction(schedule, {
        action, attempt_id: item.id, window_start: item.window_start, date: item.date, member_id: memberId,
      });
      await onChanged();
    } catch { setError(true); }
    finally { setPending(false); }
  };
  if (!reviews.length) return null;
  return (
    <section className={ui.section}>
      <h3 className={ui.sectionTitle}>{t('familyTasks.reviews')}</h3>
      {error && <p role="alert">{t('familyTasks.error')}</p>}
      {reviews.map(review => (
        <article className={ui.inset} key={review.id}>
          <strong>{review.title}</strong> · {review.date} · {t(`familyTasks.review.${review.status}`)}
          {review.photo_url && <p><a href={review.photo_url} target="_blank" rel="noreferrer">{t('familyTasks.photo')}</a></p>}
          <ul>
            {review.members.map(m => <li key={m.user_id}>
              {m.name} · {m.points} · {t(`familyTasks.member.${m.state}`)}
              {review.mode === 'joint' && review.status === 'waiting' && m.state === 'waiting' &&
                <button type="button" className={ui.btnGhost} disabled={pending} onClick={() => act(review, 'confirm', m.user_id)}>
                  {t('familyTasks.confirmMember')}
                </button>}
              {review.mode === 'joint' && review.status !== 'rejected' && review.status !== 'withdrawn' &&
                <button type="button" className={ui.btnGhost} disabled={pending}
                onClick={() => act(review, m.state === 'excluded' ? 'include' : 'exclude', m.user_id)}>
                {t(m.state === 'excluded' ? 'familyTasks.include' : 'familyTasks.exclude')}
              </button>}
            </li>)}
          </ul>
          <div className={ui.actionsEnd}>
            {review.status === 'approved' ? (
              <button type="button" className={ui.btnGhost} disabled={pending} onClick={() => act(review, 'undo')}>{t('familyTasks.undo')}</button>
            ) : (review.status === 'waiting' || review.status === 'approval') && <>
              <button type="button" className={ui.btnGhost} disabled={pending} onClick={() => act(review, 'reject')}>{t('familyTasks.reject')}</button>
              <button type="button" className={ui.btnPrimary} disabled={pending} onClick={() => act(review, 'approve')}>{t('familyTasks.approve')}</button>
            </>}
          </div>
        </article>
      ))}
    </section>
  );
}
