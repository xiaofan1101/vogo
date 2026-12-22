import { $t } from '#/locales';

export function formatUptime(seconds: number): string {
  const days = Math.floor(seconds / 86_400);
  const hours = Math.floor((seconds % 86_400) / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  return [
    days && $t('monitor.server.uptimeDays', { value: days }),
    hours && $t('monitor.server.uptimeHours', { value: hours }),
    $t('monitor.server.uptimeMinutes', { value: minutes }),
  ]
    .filter(Boolean)
    .join('');
}
