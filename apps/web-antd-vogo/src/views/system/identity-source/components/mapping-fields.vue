<script setup lang="ts">
import type { IdentitySource } from '#/api/system/identity-source';

import { $t } from '#/locales';

defineOptions({ name: 'IdentityMappingFields' });

defineProps<{
  dataOnly: boolean;
  disabled: boolean;
  loginOnly: boolean;
  roleOptions: { label: string; value: string }[];
}>();
// 与组织字段一样直接编辑抽屉里的身份源表单，保存由抽屉统一提交。
const form = defineModel<IdentitySource>('form', { required: true });
const t = (key: string) => $t(`identity.${key}`);
</script>

<template>
  <a-form layout="vertical" :disabled="disabled">
    <template v-if="!dataOnly">
      <a-form-item :label="t(loginOnly ? 'federationGroups' : 'allowedGroups')">
        <a-select v-model:value="form.config.allowedGroups" mode="tags" />
        <p class="identity-help">
          {{ t(loginOnly ? 'federationGroupsHint' : 'groupsHint') }}
        </p>
      </a-form-item>
      <a-form-item :label="t(loginOnly ? 'loginAutoCreate' : 'autoCreate')">
        <a-switch v-model:checked="form.autoCreate" />
        <p class="identity-help">{{ t('autoHint') }}</p>
      </a-form-item>
      <div v-for="(mapping, index) in form.mappings" :key="index" class="identity-mapping">
        <a-input
          v-model:value="mapping.externalGroup"
          :placeholder="t(loginOnly ? 'federationGroups' : 'groupPlaceholder')"
        />
        <a-select
          v-model:value="mapping.roleId"
          :options="roleOptions"
          show-search
          option-filter-prop="label"
          :placeholder="t('role')"
        />
        <a-button danger @click="form.mappings.splice(index, 1)">
          {{ t('remove') }}
        </a-button>
      </div>
      <a-button class="my-4" @click="form.mappings.push({ externalGroup: '', roleId: '' })">
        {{ t('addMapping') }}
      </a-button>
    </template>
    <div class="identity-grid">
      <a-form-item v-if="!loginOnly" :label="t('syncInterval')">
        <a-input-number v-model:value="form.syncInterval" :min="300" :max="86400" />
      </a-form-item>
      <a-form-item v-if="!dataOnly" :label="t(loginOnly ? 'loginValidity' : 'staleSeconds')">
        <a-input-number v-model:value="form.staleSeconds" :min="60" :max="3600" />
      </a-form-item>
      <a-form-item v-if="!dataOnly && !loginOnly" :label="t('maxRevokePercent')">
        <a-input-number v-model:value="form.maxRevokePercent" :min="0" :max="100" />
      </a-form-item>
    </div>
    <p class="identity-help">
      {{ t(loginOnly ? 'federationSessionHint' : dataOnly ? 'hrSyncHint' : 'syncHint') }}
    </p>
  </a-form>
</template>

<style scoped>
.identity-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0 20px;
}

.identity-help {
  margin-top: 8px;
  font-size: 12px;
  color: var(--ant-color-text-secondary);
}

.identity-mapping {
  display: grid;
  grid-template-columns: 1fr 1fr auto;
  gap: 12px;
  margin-bottom: 12px;
}

@media (max-width: 640px) {
  .identity-grid,
  .identity-mapping {
    grid-template-columns: 1fr;
  }
}
</style>
