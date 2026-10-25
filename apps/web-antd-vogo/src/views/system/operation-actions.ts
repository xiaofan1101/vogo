export function exportTaskActions(status: string) {
  return {
    cancel: status === 'queued' || status === 'running',
    download: status === 'succeeded',
    retry: status === 'failed',
  };
}

// 各业务队列可能出现的全部状态，按处理先后排列。
const queueStatuses: Record<string, string[]> = {
  attachment_delete: ['provisioning', 'pending', 'processing', 'done', 'failed', 'cancelled'],
  export_task: ['queued', 'running', 'succeeded', 'failed', 'cancelled', 'expired'],
  monitor_alert_delivery: ['queued', 'sending', 'sent', 'failed', 'cancelled'],
};

export function queueStatusOptions(queue: string): string[] {
  return queueStatuses[queue] ?? [];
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
