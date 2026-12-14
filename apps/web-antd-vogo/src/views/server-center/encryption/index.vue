<script lang="ts" setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { onBeforeRouteLeave } from 'vue-router';

import { Modal } from 'ant-design-vue';

import BusinessDataView from '#/components/business-data-view.vue';
import { $t } from '#/locales';

import { t } from './options';
import EncryptionPanel from './panel.vue';

/** 「Server中心 → 加密主密钥」：主密钥配置、本地主密钥持有情况、历史主密钥和重新加密。 */
defineOptions({ name: 'ServerEncryption' });

const panel = ref<InstanceType<typeof EncryptionPanel>>();
// 设置表单有没有没保存的改动；有改动时刷新、离开页面前要确认。
const dirty = ref(false);
const loading = computed(() => panel.value?.loading ?? false);

function confirmLeave(onOk: () => void, onCancel?: () => void) {
  Modal.confirm({
    cancelText: $t('system.texts.continueEditing'),
    content: $t(
      'system.texts.unsavedChangesWillBeLostAfterLeavingSaveFirstOrConfirmThatYouWantToLeave',
    ),
    okText: $t('system.texts.leave'),
    onCancel,
    onOk,
    title: $t('system.texts.thereAreUnsavedChanges'),
  });
}

// 刷新会按最新配置重建表单，丢掉没保存的改动。
function handleReload() {
  if (!dirty.value) {
    panel.value?.reload();
    return;
  }
  confirmLeave(() => panel.value?.reload());
}

function handleBeforeUnload(event: BeforeUnloadEvent) {
  if (!dirty.value) return;
  event.preventDefault();
  event.returnValue = '';
}

onMounted(() => window.addEventListener('beforeunload', handleBeforeUnload));
onBeforeUnmount(() => window.removeEventListener('beforeunload', handleBeforeUnload));

onBeforeRouteLeave((_to, _from, next) => {
  if (!dirty.value) {
    next();
    return;
  }
  confirmLeave(
    () => next(),
    () => next(false),
  );
});
</script>

<template>
  <BusinessDataView :description="t('description')" :title="t('title')">
    <template #actions>
      <a-space>
        <a-button :loading="loading" data-test="encryption-reload" @click="handleReload">
          {{ t('refresh') }}
        </a-button>
        <a-button
          v-if="panel?.canSave"
          data-test="encryption-save"
          type="primary"
          @click="panel?.save()"
        >
          {{ t('save') }}
        </a-button>
      </a-space>
    </template>
    <EncryptionPanel ref="panel" @dirty-change="dirty = $event" />
  </BusinessDataView>
</template>
