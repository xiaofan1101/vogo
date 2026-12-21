import { formatDateTime } from '@vben/utils';

import { $t } from '#/locales';
import { randomUUID } from '#/utils/random-uuid';
export const t = (key: string) => $t(`flow-center.${key}`);
export const timeText = (value?: string) => formatDateTime(value) || '—';
export const statusColor = (s: string) =>
  ({
    approved: 'green',
    rejected: 'red',
    running: 'blue',
    returned: 'orange',
    blocked: 'red',
    cancelled: 'default',
    pending: 'blue',
    read: 'green',
  })[s] || 'default';
export const requestKey = () => randomUUID();
