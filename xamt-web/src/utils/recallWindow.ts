import { t } from '../i18n/mn';

/** Matches mgl-messaging default MESSAGE_RECALL_WINDOW (2 minutes). */
export const RECALL_WINDOW_MS = 2 * 60 * 1000;

export const RECALL_WINDOW_EXPIRED_MESSAGE = t('recallWindowExpired');

export function isRecallWindowOpen(createdAt: string, nowMs = Date.now()): boolean {
  const createdMs = Date.parse(createdAt);
  if (Number.isNaN(createdMs)) return false;
  return nowMs - createdMs <= RECALL_WINDOW_MS;
}

export function isRecallWindowExpiredError(err: unknown): boolean {
  const raw = err instanceof Error ? err.message : String(err);
  return raw.includes('recall time window expired');
}
