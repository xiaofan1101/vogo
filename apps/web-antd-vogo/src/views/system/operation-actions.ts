export function exportTaskActions(status: string) {
  return {
    cancel: status === 'queued' || status === 'running',
    download: status === 'succeeded',
    retry: status === 'failed',
  };
}

const retryableQueueStatuses: Record<string, string[]> = {
  attachment_delete: ['failed'],
  export_task: ['failed'],
  monitor_alert_delivery: ['failed'],
};

const cancellableQueueStatuses: Record<string, string[]> = {
  attachment_delete: ['pending', 'provisioning', 'processing'],
  export_task: ['queued', 'running'],
  monitor_alert_delivery: ['queued', 'sending'],
};

export function queueItemActions(
  queue: string,
  status: string,
  serverCapabilities: { canCancel: boolean; canRetry: boolean },
) {
  return {
    cancel:
      serverCapabilities.canCancel && (cancellableQueueStatuses[queue] || []).includes(status),
    retry: serverCapabilities.canRetry && (retryableQueueStatuses[queue] || []).includes(status),
  };
}
