<script lang="ts" setup>
import type { ConfigApi } from '#/api/system/config';

import { computed } from 'vue';

import { formatDateTime } from '@vben/utils';

import { $t } from '#/locales';

defineOptions({ name: 'ObservabilityStatus' });

const props = defineProps<{ status: ConfigApi.ObservabilityStatus }>();

interface StatusLine {
  key: string;
  label: string;
  details: string[];
  problems: string[];
  running: boolean;
}

const lines = computed<StatusLine[]>(() => {
  const { metrics, tracing } = props.status;
  const metricsDetails = metrics.running
    ? [
        $t('system.texts.metricsListening', { address: metrics.address }),
        $t(
          metrics.tokenRequired
            ? 'system.texts.metricsTokenRequired'
            : 'system.texts.metricsTokenNotRequired',
        ),
      ]
    : [];
  const tracingDetails = tracing.running
    ? [
        $t('system.texts.tracingExportingTo', {
          collector: tracing.collector,
          percent: tracing.samplePercent,
        }),
      ]
    : [];
  const tracingProblems = tracing.error
    ? [$t('system.texts.observabilityApplyFailed', { error: tracing.error })]
    : [];
  if (tracing.running && tracing.lastExportError) {
    tracingProblems.push(
      $t('system.texts.tracingLastExportFailed', {
        error: tracing.lastExportError,
        time: tracing.lastExportErrorAt ? formatDateTime(tracing.lastExportErrorAt) : '',
      }),
    );
  }
  return [
    {
      details: metricsDetails,
      key: 'metrics',
      label: $t('system.texts.metricsEndpoint'),
      problems: metrics.error
        ? [$t('system.texts.observabilityApplyFailed', { error: metrics.error })]
        : [],
      running: metrics.running,
    },
    {
      details: tracingDetails,
      key: 'tracing',
      label: $t('system.texts.tracing'),
      problems: tracingProblems,
      running: tracing.running,
    },
  ];
});

const hasProblem = computed(() => lines.value.some((line) => line.problems.length > 0));
</script>

<template>
  <a-alert
    class="mb-4"
    data-test="observability-status"
    :message="$t('system.texts.observabilityStatus')"
    show-icon
    :type="hasProblem ? 'warning' : 'info'"
  >
    <template #description>
      <ul class="observability-status-list">
        <li v-for="line in lines" :key="line.key">
          <strong>{{ line.label }}</strong>
          <a-tag class="ms-2" :color="line.running ? 'green' : 'default'">
            {{
              $t(
                line.running
                  ? 'system.texts.observabilityRunning'
                  : 'system.texts.observabilityStopped',
              )
            }}
          </a-tag>
          <span v-for="detail in line.details" :key="detail" class="observability-status-detail">
            {{ detail }}
          </span>
          <div v-for="problem in line.problems" :key="problem" class="observability-status-problem">
            {{ problem }}
          </div>
        </li>
      </ul>
      <div class="observability-status-hint">{{ $t('system.texts.observabilityStatusHint') }}</div>
    </template>
  </a-alert>
</template>

<style scoped>
.observability-status-list {
  display: grid;
  gap: 6px;
  padding: 0;
  margin: 0;
  list-style: none;
}

.observability-status-detail {
  margin-inline-end: 12px;
  overflow-wrap: anywhere;
}

.observability-status-problem {
  margin-top: 2px;
  color: hsl(var(--destructive));
  overflow-wrap: anywhere;
}

.observability-status-hint {
  margin-top: 8px;
  font-size: 12px;
  color: hsl(var(--muted-foreground));
}
</style>
