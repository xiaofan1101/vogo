<script setup lang="ts">
import type { ConfigCenterApi } from '#/api/config-center';

import { reactive, ref } from 'vue';

import { saveConfigItemApi } from '#/api/config-center';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import { $t } from '#/locales';

import { useConfigSave } from '../use-config-save';
defineOptions({ name: 'ConfigItemEditor' });
const props = defineProps<{ namespace?: ConfigCenterApi.Namespace; reload: () => Promise<void> }>();
const { saving, withSave } = useConfigSave();
const itemOpen = ref(false);

const itemForm = reactive({
  id: '',
  isSecret: false,
  keepSecret: false,
  key: '',
  remark: '',
  sort: 0,
  status: 1,
  value: '',
  valueType: 'string',
});

function openItem(record?: ConfigCenterApi.Item) {
  Object.assign(itemForm, {
    id: record?.id ?? '',
    isSecret: record?.isSecret ?? false,
    keepSecret: record?.isSecret ?? false,
    key: record?.key ?? (props.namespace?.format === 'properties' ? '' : 'content'),
    remark: record?.remark ?? '',
    sort: record?.sort ?? 0,
    status: record?.status ?? 1,
    value: '',
    valueType: record?.valueType ?? 'string',
  });
  if (record && !record.isSecret) itemForm.value = record.value;
  itemOpen.value = true;
}

async function saveItem() {
  await withSave(
    () =>
      saveConfigItemApi({
        ...itemForm,
        keepSecret: itemForm.keepSecret && !itemForm.value,
        namespaceId: props.namespace?.id,
      }),
    () => (itemOpen.value = false),
    props.reload,
  );
}

defineExpose({ open: openItem });
</script>
<template>
  <FormDrawer
    icon="lucide:sliders-horizontal"
    v-model:open="itemOpen"
    :confirm-loading="saving"
    :title="
      itemForm.id
        ? $t('config-center.config.editConfigItem')
        : $t('config-center.config.createConfigItem')
    "
    @ok="saveItem"
  >
    <a-form layout="vertical">
      <FormSection>
        <a-form-item
          class="field-wide"
          :label="$t('config-center.config.configKey')"
          required
          data-field="key"
          data-field-resource="config-center:item"
        >
          <a-input
            v-model:value="itemForm.key"
            :disabled="namespace?.format !== 'properties' || !!itemForm.id"
          />
        </a-form-item>

        <a-form-item
          :label="$t('config-center.config.valueType')"
          data-field="valueType"
          data-field-resource="config-center:item"
        >
          <a-select
            v-model:value="itemForm.valueType"
            :options="
              ['string', 'number', 'boolean', 'json', 'text'].map((value) => ({
                label: value,
                value,
              }))
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('config-center.config.secretConfig')"
          data-field="isSecret"
          data-field-resource="config-center:item"
        >
          <a-switch v-model:checked="itemForm.isSecret" /><span class="ms-2 text-gray-500">{{
            $t('config-center.config.encryptedStorage')
          }}</span>
        </a-form-item>

        <a-form-item
          class="field-wide"
          :label="$t('config-center.config.configValue')"
          :extra="
            itemForm.keepSecret && !itemForm.value
              ? $t('config-center.config.keepSecretTip')
              : undefined
          "
          data-field="value"
          data-field-resource="config-center:item"
        >
          <a-textarea
            v-model:value="itemForm.value"
            class="font-mono"
            :placeholder="
              itemForm.isSecret
                ? $t('config-center.config.secretValuePlaceholder')
                : $t('config-center.config.valuePlaceholder')
            "
            :rows="namespace?.format === 'properties' ? 6 : 14"
          />
        </a-form-item>
        <a-form-item
          class="field-wide"
          :label="$t('config-center.common.remark')"
          data-field="remark"
          data-field-resource="config-center:item"
        >
          <a-input v-model:value="itemForm.remark" :maxlength="500" show-count />
        </a-form-item>
      </FormSection>
    </a-form>
  </FormDrawer>
</template>
