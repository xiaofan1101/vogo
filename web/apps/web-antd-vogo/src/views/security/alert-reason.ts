import type { LoginLogApi } from '#/api/system/login-log';

import { $t } from '#/locales';

export const alertColors: Record<LoginLogApi.Reason, string> = {
  device: 'blue',
  location: 'orange',
  both: 'red',
};
export function alertOptions() {
  return (['device', 'location', 'both'] as const).map((value) => ({
    value,
    label: $t(`security.center.${value}`),
  }));
}
