<script setup lang="ts">
import type { AlertBotOption } from '#/api/bot';

import { computed, onMounted, ref } from 'vue';

import { useAccess } from '@vben/access';

import { getAlertBotOptionsApi } from '#/api/bot';
import UserSelect from '#/components/user-select.vue';
import { $t } from '#/locales';

import AlertBotManager from './alert-bot-manager.vue';

defineOptions({ name: 'AlertBotSelect' });

/** 告警规则里选告警机器人和私信人员；选中的机器人都发。 */
const botIds = defineModel<string[]>('botIds', { required: true });
const userIds = defineModel<string[]>('userIds', { required: true });

const { hasAccessByCodes } = useAccess();
const options = ref<AlertBotOption[]>([]);
const managerOpen = ref(false);

const selectOptions = computed(() =>
  options.value.map((item) => ({
    label: `${item.name} · ${$t(`bot.platforms.${item.platform}`)}${
      item.status === 1 ? '' : ` (${$t('bot.disabled')})`
    }`,
    value: item.id,
  })),
);
// 选中的机器人都没有机器人应用时不能私信；已经选了人时仍显示，方便去掉。
const canMessagePeople = computed(
  () =>
    userIds.value.length > 0 ||
    options.value.some((item) => item.hasApp && botIds.value.includes(item.id)),
);

async function load() {
  const data = await getAlertBotOptionsApi();
  options.value = data.items ?? [];
}
onMounted(load);
</script>

<template>
  <div class="space-y-3">
    <a-space-compact block>
      <a-select
        v-model:value="botIds"
        class="min-w-0 flex-1"
        mode="multiple"
        option-filter-prop="label"
        :options="selectOptions"
        :placeholder="$t('bot.selectAlertBots')"
      />
      <a-button
        v-if="hasAccessByCodes(['monitor:alert-rule:manage', 'job-center:alert:manage'])"
        @click="managerOpen = true"
      >
        {{ $t('bot.manageAlertBots') }}
      </a-button>
    </a-space-compact>
    <div v-if="canMessagePeople">
      <div class="mb-1">{{ $t('bot.alsoMessage') }}</div>
      <UserSelect v-model:value="userIds" mode="multiple" :placeholder="$t('bot.selectPeople')" />
    </div>
    <AlertBotManager v-model:open="managerOpen" @changed="load" />
  </div>
</template>
