<script setup lang="ts">
import type { TimezoneChoice } from './filter';

import { computed, nextTick, ref, unref } from 'vue';

import { createIconifyIcon } from '@vben/icons';
import { $t } from '@vben/locales';
import { useTimezoneStore } from '@vben/stores';

import { useVbenModal } from '@vben-core/popup-ui';
import {
  Input,
  RadioGroup,
  RadioGroupItem,
  VbenIconButton,
} from '@vben-core/shadcn-ui';

import { filterTimezoneOptions } from './filter';

withDefaults(defineProps<{ showButton?: boolean }>(), { showButton: true });

const TimezoneIcon = createIconifyIcon('fluent-mdl2:world-clock');

const timezoneStore = useTimezoneStore();

const timezoneRef = ref<string | undefined>();

const timezoneOptionsRef = ref<TimezoneChoice[]>([]);

const keywordRef = ref('');

const listRef = ref<HTMLElement>();

const visibleOptions = computed(() =>
  filterTimezoneOptions(timezoneOptionsRef.value, String(keywordRef.value)),
);

// 选项可能有几百个：打开时把当前时区滚到列表中间，免得要手动找。
async function revealSelected() {
  await nextTick();
  const value = unref(timezoneRef);
  if (!value) return;
  listRef.value
    ?.querySelector(`[data-timezone="${CSS.escape(value)}"]`)
    ?.scrollIntoView({ block: 'center' });
}

const [Modal, modalApi] = useVbenModal({
  fullscreenButton: false,
  onConfirm: async () => {
    try {
      modalApi.setState({ confirmLoading: true });
      const timezone = unref(timezoneRef);
      if (timezone) {
        await timezoneStore.setTimezone(timezone);
      }
      modalApi.close();
    } finally {
      modalApi.setState({ confirmLoading: false });
    }
  },
  async onOpenChange(isOpen) {
    if (isOpen) {
      keywordRef.value = '';
      timezoneRef.value = unref(timezoneStore.timezone);
      timezoneOptionsRef.value = await timezoneStore.getTimezoneOptions();
      await revealSelected();
    }
  },
});

function open() {
  modalApi.open();
}

defineExpose({ open });
</script>

<template>
  <div>
    <VbenIconButton
      v-if="showButton"
      :tooltip="$t('ui.widgets.timezone.setTimezone')"
      class="hover:animate-[shrink_0.3s_ease-in-out]"
      @click="open"
    >
      <TimezoneIcon class="size-4 text-foreground" />
    </VbenIconButton>
    <Modal :title="$t('ui.widgets.timezone.setTimezone')">
      <div class="timezone-container">
        <Input
          v-model="keywordRef"
          :aria-label="$t('ui.widgets.timezone.search')"
          :placeholder="$t('ui.widgets.timezone.search')"
          class="mb-3"
        />
        <div ref="listRef" class="max-h-[50vh] overflow-y-auto pr-2">
          <RadioGroup v-model="timezoneRef" class="flex flex-col gap-2">
            <div
              class="flex cursor-pointer items-center gap-2"
              v-for="item in visibleOptions"
              :key="`container${item.value}`"
              :data-timezone="item.value"
            >
              <RadioGroupItem :id="item.value" :value="item.value" />
              <label :for="item.value" class="cursor-pointer">{{
                item.label
              }}</label>
            </div>
          </RadioGroup>
          <p
            v-if="visibleOptions.length === 0"
            class="py-4 text-center text-sm text-muted-foreground"
          >
            {{ $t('ui.widgets.timezone.noMatch') }}
          </p>
        </div>
      </div>
    </Modal>
  </div>
</template>

<style scoped>
.timezone-container {
  @apply px-5;
}
</style>
