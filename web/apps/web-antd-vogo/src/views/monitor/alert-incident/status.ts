import { $t } from '#/locales';

export function alertIncidentStatusLabel(status: string) {
  return $t(`operations.alert.${status}`);
}

export function alertIncidentStatusColor(status: string) {
  if (status === 'firing') return 'red';
  if (status === 'acknowledged') return 'orange';
  return 'green';
}

export function canAcknowledgeAlertIncident(status: string) {
  return status === 'firing';
}

export function canResolveAlertIncident(status: string) {
  return status === 'firing' || status === 'acknowledged';
}
