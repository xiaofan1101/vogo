<script setup lang="ts">
import type { IdentityAccount } from '#/api/system/identity-source';

import { computed, ref, watch } from 'vue';

import { bindIdentityAccountApi } from '#/api/system/identity-source';
import { getUserListApi } from '#/api/system/user';
import { useModalSubmit } from '#/composables/use-modal-submit';
import { $t } from '#/locales';

defineOptions({ name: 'IdentityAccountBindDialog' });

const props = defineProps<{ loginOnly: boolean; record?: IdentityAccount }>();
const emit = defineEmits<{ success: [sourceId: string] }>();
const open = defineModel<boolean>('open', { default: false });
const t = (key: string) => $t(`identity.${key}`);

const bindUserId = ref<string>();
const userOptions = ref<{ label: string; value: string }[]>([]);
const accountId = computed(() => (open.value ? props.record?.id : undefined));
const keyword = ref('');
const searching = ref(false);
const { modalProps, submit, submitting } = useModalSubmit(open, bind, () => props.record?.id);

watch(accountId, () => {
  keyword.value = '';
});

watch(
  [accountId, keyword],
  async ([id, username], _, onCleanup) => {
    bindUserId.value = undefined;
    userOptions.value = [];
    searching.value = Boolean(id);
    if (!id) return;
    let current = true;
    onCleanup(() => {
      current = false;
    });
    try {
      const result = await getUserListApi({ username, page: 1, pageSize: 50 });
      if (!current) return;
      userOptions.value = result.items
        .filter((row) => !row.isPlatformSuperAdmin)
        .map((row) => ({ label: `${row.realName} (${row.username})`, value: row.id }));
    } catch {
      // 请求层已提示，搜索失败时保持候选列表为空。
    } finally {
      if (current) searching.value = false;
    }
  },
  { immediate: true },
);

async function bind(close: () => void) {
  const id = accountId.value;
  const sourceId = props.record?.sourceId;
  if (!id || !sourceId || !bindUserId.value || searching.value) return;
  await bindIdentityAccountApi(id, bindUserId.value);
  close();
  emit('success', sourceId);
}
</script>

<template>
  <a-modal
    centered
    v-model:open="open"
    v-bind="modalProps"
    :title="t('bind')"
    :ok-button-props="{ disabled: !bindUserId || searching }"
    @ok="submit"
  >
    <a-alert class="mb-4" type="warning" :message="t('bindHint')" />
    <p v-if="!loginOnly" class="mb-4 text-muted-foreground">
      {{ t('directoryBindPersonnelHint') }}
    </p>
    <a-select
      :key="accountId"
      v-model:value="bindUserId"
      style="width: 100%"
      show-search
      :filter-option="false"
      :disabled="submitting"
      :options="userOptions"
      :loading="searching"
      @search="(value: string) => (keyword = value)"
    />
  </a-modal>
</template>
