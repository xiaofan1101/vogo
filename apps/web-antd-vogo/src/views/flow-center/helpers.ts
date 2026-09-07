import dayjs from 'dayjs';

import { $t } from '#/locales';
export const t = (key: string) => $t(`flow-center.${key}`);
export const timeText = (value?: string) =>
  value ? dayjs(value).format('YYYY-MM-DD HH:mm:ss') : '—';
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
export const requestKey = () => crypto.randomUUID();
