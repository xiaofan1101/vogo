<script lang="ts" setup>
import type { CronRule } from '#/utils/cron-builder';

import { ref } from 'vue';

import { $t } from '#/locales';
import { buildCronExpression, CRON_RULE_KINDS, DEFAULT_CRON_RULE } from '#/utils/cron-builder';

defineOptions({ name: 'CronExpressionInput' });
defineProps<{ maxlength?: number; placeholder?: string }>();
const emit = defineEmits<{ apply: [expression: string] }>();
const expression = defineModel<string>('value');
const WEEKDAYS = [1, 2, 3, 4, 5, 6, 0];
const generatorOpen = ref(false);
const rule = ref<CronRule>({ ...DEFAULT_CRON_RULE });

function applyGenerator() {
  const next = buildCronExpression(rule.value);
  expression.value = next;
  generatorOpen.value = false;
  emit('apply', next);
}
</script>

<template>
  <a-input-group compact class="cron-expression-input">
    <a-input
      v-model:value="expression"
      :maxlength="maxlength"
      :placeholder="placeholder ?? $t('system.texts.enterACronExpression')"
    />
    <a-button data-test="cron-generator-toggle" @click="generatorOpen = !generatorOpen">
      {{ $t('system.texts.cronGenerator') }}
    </a-button>
  </a-input-group>
  <div v-if="generatorOpen" class="cron-generator">
    <a-select
      v-model:value="rule.kind"
      :options="
        CRON_RULE_KINDS.map((kind) => ({
          label: $t(`system.texts.cronRule.${kind}`),
          value: kind,
        }))
      "
      class="cron-generator-kind"
    />
    <template v-if="rule.kind === 'everyMinutes'">
      <a-input-number v-model:value="rule.minutes" :max="59" :min="1" />
      <span>{{ $t('system.texts.minutes') }}</span>
    </template>
    <a-select
      v-if="rule.kind === 'weekly'"
      v-model:value="rule.weekday"
      :options="WEEKDAYS.map((day) => ({ label: $t(`system.texts.weekdays.${day}`), value: day }))"
      class="cron-generator-day"
    />
    <template v-if="rule.kind === 'monthly'">
      <a-input-number v-model:value="rule.day" :max="28" :min="1" />
      <span>{{ $t('system.texts.dayOfMonth') }}</span>
    </template>
    <template v-if="rule.kind === 'daily' || rule.kind === 'weekly' || rule.kind === 'monthly'">
      <a-input-number v-model:value="rule.hour" :max="23" :min="0" />
      <span>:</span>
    </template>
    <a-input-number
      v-if="rule.kind !== 'everyMinutes'"
      v-model:value="rule.minute"
      :max="59"
      :min="0"
    />
    <a-button data-test="cron-generator-apply" type="primary" @click="applyGenerator">
      {{ $t('system.texts.apply') }}
    </a-button>
  </div>
</template>

<style scoped>
.cron-expression-input {
  display: flex;
}

.cron-generator {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-items: center;
  padding: 12px;
  margin-top: 8px;
  background: var(--ant-color-fill-quaternary);
  border-radius: 6px;
}

.cron-generator-kind {
  width: 140px;
}

.cron-generator-day {
  width: 100px;
}
</style>
