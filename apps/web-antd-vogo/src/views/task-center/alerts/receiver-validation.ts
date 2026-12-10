import type { AlertChannel } from '#/api/job-center';

const emailReceiverPattern = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

export function isValidAlertReceiver(channel: AlertChannel, receiver: string) {
  const value = receiver.trim();
  if (channel === 'inbox')
    return /^[1-9]\d{0,18}$/.test(value) && BigInt(value) <= 9_223_372_036_854_775_807n;
  if (channel === 'email') return emailReceiverPattern.test(value);

  try {
    const url = new URL(value);
    return url.protocol === 'https:' && Boolean(url.hostname);
  } catch {
    return false;
  }
}
