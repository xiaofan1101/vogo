import type { AlertChannel } from '#/api/job-center';

const emailReceiverPattern = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

export function isValidAlertReceiver(channel: AlertChannel, receiver: string) {
  const value = receiver.trim();
  if (channel === 'email') return emailReceiverPattern.test(value);

  try {
    const url = new URL(value);
    return url.protocol === 'https:' && Boolean(url.hostname);
  } catch {
    return false;
  }
}
