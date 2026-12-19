<script setup lang="ts">
import type { ConfigCenterApi } from '#/api/config-center';

import { reactive, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { getConfigItemSyncTargetsApi, syncConfigItemsApi } from '#/api/config-center';
import { $t } from '#/locales';
defineOptions({ name: 'ConfigSyncDialog' });
const props = defineProps<{
  namespace?: ConfigCenterApi.Namespace;
  parentLabel: string;
  itemCount: number;
  selectedIds: string[];
}>();
const syncOpen = defineModel<boolean>('open', { default: false });
const saving = ref(false);

const syncTargetsLoading = ref(false);

const syncTargets = ref<ConfigCenterApi.ItemSyncTarget[]>([]);

const syncForm = reactive({
  itemRange: 'all' as 'all' | 'selected',
  strategy: 'cover' as 'cover' | 'ignore',
  targetClusterIds: [] as string[],
});

watch(syncOpen, async (value) => {
  if (!value || !props.namespace) return;
  Object.assign(syncForm, {
    itemRange: props.selectedIds.length > 0 ? 'selected' : 'all',
    strategy: 'cover',
    targetClusterIds: [],
  });
  syncTargets.value = [];
  syncTargetsLoading.value = true;
  try {
    const result = await getConfigItemSyncTargetsApi(props.namespace.id);
    syncTargets.value = result.items;
  } finally {
    syncTargetsLoading.value = false;
  }
});

async function handleSync() {
  if (!props.namespace) return;
  if (syncForm.targetClusterIds.length === 0) {
    message.warning($t('config-center.config.selectTargetEnvironment'));
    return;
  }
  if (syncForm.itemRange === 'selected' && props.selectedIds.length === 0) {
    message.warning($t('config-center.config.selectSyncItems'));
    return;
  }
  saving.value = true;
  try {
    const result = await syncConfigItemsApi({
      itemIds: syncForm.itemRange === 'selected' ? props.selectedIds : [],
      sourceNamespaceId: props.namespace.id,
      strategy: syncForm.strategy,
      targetClusterIds: syncForm.targetClusterIds,
    });
    message.success(
      $t('config-center.config.syncSuccess', {
        changed: result.changedCount,
        targets: result.targetCount,
      }),
    );
    syncOpen.value = false;
  } finally {
    saving.value = false;
  }
}
</script>
<template>
  <a-modal
    centered
    v-model:open="syncOpen"
    :body-style="{ maxHeight: 'calc(100vh - 240px)', overflowY: 'auto' }"
    :confirm-loading="saving"
    :title="$t('config-center.config.syncConfiguration')"
    width="680px"
    @ok="handleSync"
  >
    <a-alert
      class="mb-4"
      :description="$t('config-center.config.syncDescription')"
      :message="$t('config-center.config.syncDraftOnly')"
      show-icon
      type="info"
    />
    <a-form layout="vertical">
      <a-form-item :label="$t('config-center.config.sourceLocation')">
        <a-input :value="`${parentLabel} / ${namespace?.name ?? ''}`" disabled />
      </a-form-item>
      <a-form-item :label="$t('config-center.config.targetEnvironment')" required>
        <a-spin :spinning="syncTargetsLoading">
          <a-checkbox-group v-model:value="syncForm.targetClusterIds" class="sync-target-list">
            <div v-for="target in syncTargets" :key="target.environmentId" class="sync-target-row">
              <a-checkbox
                :disabled="!target.available"
                :value="target.clusterId || `environment-${target.environmentId}`"
              >
                <span class="sync-target-title">
                  {{ target.environmentCode }} / {{ target.clusterName || target.clusterCode }}
                </span>
              </a-checkbox>
              <span class="sync-target-detail">
                <template v-if="target.available">
                  {{
                    target.namespaceExists
                      ? $t('config-center.config.updateExistingNamespace', {
                          name: namespace?.name,
                        })
                      : $t('config-center.config.createNamespaceAutomatically', {
                          name: namespace?.name,
                        })
                  }}
                  <template v-if="target.dataCenter"> · {{ target.dataCenter }}</template>
                </template>
                <template v-else>{{ target.unavailableReason }}</template>
              </span>
            </div>
          </a-checkbox-group>
          <a-empty
            v-if="!syncTargetsLoading && syncTargets.length === 0"
            :description="$t('config-center.config.noOtherEnvironments')"
          />
        </a-spin>
      </a-form-item>
      <a-form-item :label="$t('config-center.config.syncScope')">
        <a-radio-group v-model:value="syncForm.itemRange">
          <a-radio value="all">
            {{ $t('config-center.config.allConfigs', { total: itemCount }) }}
          </a-radio>
          <a-radio :disabled="selectedIds.length === 0" value="selected">
            {{ $t('config-center.config.selectedConfigs', { total: selectedIds.length }) }}
          </a-radio>
        </a-radio-group>
      </a-form-item>
      <a-form-item :label="$t('config-center.config.duplicateHandling')">
        <a-radio-group v-model:value="syncForm.strategy">
          <a-radio value="cover">{{ $t('config-center.config.overwriteDuplicates') }}</a-radio>
          <a-radio value="ignore">{{ $t('config-center.config.keepDuplicates') }}</a-radio>
        </a-radio-group>
      </a-form-item>
    </a-form>
  </a-modal>
</template>
<style scoped>
.sync-target-list {
  display: block;
  max-height: 260px;
  overflow-y: auto;
  border-top: 1px solid hsl(var(--border));
  border-bottom: 1px solid hsl(var(--border));
}

.sync-target-row {
  display: flex;
  flex-direction: column;
  gap: 3px;
  align-items: flex-start;
  min-height: 58px;
  padding: 9px 4px;
  border-bottom: 1px solid hsl(var(--border));
}

.sync-target-row:last-child {
  border-bottom: 0;
}

.sync-target-title {
  font-weight: 500;
}

.sync-target-detail {
  padding-inline-start: 24px;
  font-size: 12px;
  color: hsl(var(--muted-foreground));
  overflow-wrap: anywhere;
}
</style>
