<script lang="ts" setup>
import type { TableExportRegistry } from './table-export';

import type { ListExport } from '#/composables/use-list-export';

import { computed, ref } from 'vue';
import { useRouter } from 'vue-router';

import { useAccess } from '@vben/access';
import { IconifyIcon } from '@vben/icons';

import { Button, Dropdown, Menu, MenuDivider, MenuItem, message, Modal } from 'ant-design-vue';

import { canCreateListExport } from '#/composables/use-list-export';
import { $t } from '#/locales';

defineOptions({ name: 'TableExportButton' });

const props = defineProps<{
  disabled?: boolean;
  readCounts?: TableExportRegistry['counts'];
  registry?: TableExportRegistry;
  listExport?: ListExport;
  run?: (selectedOnly: boolean) => Promise<void>;
  size?: 'middle' | 'small';
}>();

const exporting = ref(false);
const blocked = computed(() => exporting.value || props.disabled || props.registry?.busy?.value);
// 仅在打开菜单时计算可见表格的当前页统计，避免每次组件更新都扫描 DOM。
const counts = ref({ count: 0, selected: 0 });
function onOpenChange(open: boolean) {
  if (open)
    counts.value = props.registry?.counts() ?? props.readCounts?.() ?? { count: 0, selected: 0 };
}
const { hasAccessByCodes } = useAccess();
const router = useRouter();
const filtered = computed(() =>
  Boolean(props.listExport && Object.keys(props.listExport.filters).length > 0),
);
const allowed = computed(() => {
  const type = props.listExport?.type;
  return type !== undefined && canCreateListExport(type, hasAccessByCodes);
});
const reason = computed(() => (allowed.value ? '' : $t('operations.common.exportDenied')));

function confirmExport(total: number, ignoreFilters: boolean) {
  return new Promise<boolean>((resolve) => {
    Modal.confirm({
      title: $t('operations.common.export'),
      content: $t(
        ignoreFilters ? 'operations.common.exportIgnore' : 'operations.common.exportLarge',
        { count: total },
      ),
      onCancel: () => resolve(false),
      onOk: () => resolve(true),
    });
  });
}

async function runExport(scope: 'all' | 'filtered' | 'page' | 'selected') {
  if (blocked.value) return;
  exporting.value = true;
  try {
    const snapshot = props.listExport;
    const page = scope === 'selected' || scope === 'page';
    if (page && !snapshot?.type.startsWith('gen_')) {
      const selectedOnly = scope === 'selected';
      if (!(selectedOnly ? counts.value.selected : counts.value.count)) return;
      if (props.registry) {
        if (!(await props.registry.run(selectedOnly)))
          message.info($t('operations.common.exportEmpty'));
      } else await props.run?.(selectedOnly);
      return;
    }
    if (!snapshot) return;
    if (reason.value) {
      message.info(reason.value);
      return;
    }
    const ignore = scope === 'all' && filtered.value;
    if (scope === 'filtered' && !filtered.value) return;
    const ids = page ? props.registry?.pageIds?.(scope === 'selected') : undefined;
    if (page && !ids?.length) {
      message.info($t('operations.common.exportEmpty'));
      return;
    }
    const query = {
      ...snapshot.context,
      ...(scope === 'all' ? {} : snapshot.filters),
      ...(ids ? { selectedIds: ids } : {}),
      ...snapshot.order,
    };
    const { previewExportTaskApi, createExportTaskApi } = await import('#/api/system/operations');
    const { total, confirmRequired } = await previewExportTaskApi(snapshot.type, query);
    if (!total) {
      message.info($t('operations.common.exportEmpty'));
      return;
    }
    const confirm = confirmRequired || ignore;
    if (confirm && !(await confirmExport(total, ignore))) return;
    if (
      props.disabled ||
      props.registry?.busy?.value ||
      snapshot !== props.listExport ||
      !allowed.value
    ) {
      message.info(reason.value || $t('operations.common.exportChanged'));
      return;
    }
    await createExportTaskApi(snapshot.type, query, confirm);
    message.success($t('operations.export.createdHint'));
    if (hasAccessByCodes(['system:export:list'])) await router.push('/system/export-task');
  } catch {
    // 请求层已提示无权限、超限等错误，结束加载后允许重新选择导出范围。
  } finally {
    exporting.value = false;
  }
}
</script>

<template>
  <Dropdown @open-change="onOpenChange" :trigger="['click']" :disabled="blocked">
    <Button data-test="table-export" :disabled="blocked" :loading="exporting" :size="size">
      <template #icon><IconifyIcon icon="lucide:download" /></template>
      {{ $t('operations.common.export') }}
      <IconifyIcon icon="lucide:chevron-down" />
    </Button>
    <template #overlay>
      <Menu>
        <MenuItem key="page" :disabled="!counts.count" @click="runExport('page')">
          {{ $t('operations.common.exportPage', { count: counts.count }) }}
        </MenuItem>
        <MenuItem key="selected" :disabled="!counts.selected" @click="runExport('selected')">
          {{ $t('operations.common.exportSelected', { count: counts.selected }) }}
        </MenuItem>
        <MenuDivider v-if="listExport" />
        <MenuItem
          v-if="listExport"
          key="filtered"
          :disabled="!reason && !filtered"
          @click="runExport('filtered')"
        >
          <div :title="reason || (!filtered ? $t('operations.common.exportNoFilter') : undefined)">
            {{ $t('operations.common.exportFiltered')
            }}<span v-if="allowed && filtered && listExport?.total !== undefined">
              {{ $t('operations.common.exportCount', { count: listExport.total }) }}</span
            >
            <div v-if="!reason && !filtered" class="text-xs">
              {{ $t('operations.common.exportNoFilter') }}
            </div>
          </div>
        </MenuItem>
        <MenuItem v-if="listExport" key="all" @click="runExport('all')">
          <div :title="reason">
            {{ $t('operations.common.exportAll')
            }}<span v-if="allowed && !filtered && listExport?.total !== undefined">
              {{ $t('operations.common.exportCount', { count: listExport.total }) }}</span
            >
          </div>
        </MenuItem>
      </Menu>
    </template>
  </Dropdown>
</template>
