import { describe, expect, it } from 'vitest';

import {
  alertIncidentStatusColor,
  canAcknowledgeAlertIncident,
  canResolveAlertIncident,
} from '../monitor/alert-incident/status';
import { exportTaskActions, queueItemActions } from '../system/operation-actions';

describe('operation status actions', () => {
  it('maps alert lifecycle states to colors and valid actions', () => {
    expect(alertIncidentStatusColor('firing')).toBe('red');
    expect(alertIncidentStatusColor('acknowledged')).toBe('orange');
    expect(alertIncidentStatusColor('resolved')).toBe('green');
    expect(canAcknowledgeAlertIncident('firing')).toBe(true);
    expect(canAcknowledgeAlertIncident('acknowledged')).toBe(false);
    expect(canResolveAlertIncident('acknowledged')).toBe(true);
    expect(canResolveAlertIncident('resolved')).toBe(false);
  });

  it('exposes only valid export actions for each terminal state', () => {
    expect(exportTaskActions('queued')).toEqual({ cancel: true, download: false, retry: false });
    expect(exportTaskActions('succeeded')).toEqual({
      cancel: false,
      download: true,
      retry: false,
    });
    expect(exportTaskActions('failed')).toEqual({ cancel: false, download: false, retry: true });
  });

  it('requires both a known queue transition and the server capability', () => {
    expect(queueItemActions('export_task', 'failed', { canCancel: false, canRetry: true })).toEqual(
      { cancel: false, retry: true },
    );
    expect(
      queueItemActions('export_task', 'succeeded', { canCancel: true, canRetry: true }),
    ).toEqual({ cancel: false, retry: false });
    expect(queueItemActions('unknown', 'failed', { canCancel: true, canRetry: true })).toEqual({
      cancel: false,
      retry: false,
    });
  });
});
