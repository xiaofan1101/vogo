<script setup lang="ts">
import type { APIAppGrant, APIRegistration, APIScopeNames } from '#/api/open-api';

import { computed } from 'vue';

import FormSection from '#/components/form-section.vue';
import { $t } from '#/locales';

import ScopeFields from '../scope-fields.vue';

defineOptions({ name: 'APIAppGrantFields' });
/** codes 是可以授权的接口编码（审批时只能从申请的和已有的里选）；不传时列出全部已注册的 Token 模式接口。 */
const props = defineProps<{
  codes?: string[];
  names?: APIScopeNames;
  registrations: APIRegistration[];
  value: APIAppGrant;
}>();
const emit = defineEmits<{ change: [APIAppGrant] }>();
const t = (key: string) => $t(`api-management.${key}`);
const apiOptions = computed(() =>
  props.registrations
    .filter((api) =>
      props.codes ? props.codes.includes(api.code) : api.registered && api.authMode === 'token',
    )
    .map((api) => ({ label: `${api.name} · ${api.method} ${api.path}`, value: api.code })),
);
const allowlistText = computed(() => props.value.ipAllowlist.join('\n'));
function update(patch: Partial<APIAppGrant>) {
  emit('change', { ...props.value, ...patch });
}
function updateAllowlist(text: string) {
  update({
    ipAllowlist: text
      .split('\n')
      .map((line) => line.trim())
      .filter(Boolean),
  });
}
</script>
<template>
  <FormSection :title="t('grant')" icon="lucide:shield-check">
    <a-form-item class="field-wide" :label="t('grantedAPIs')" :extra="t('grantedAPIsHelp')">
      <a-checkbox-group
        :value="value.apiCodes"
        :options="apiOptions"
        class="grant-api-options"
        @change="update({ apiCodes: $event as string[] })"
      />
    </a-form-item>
    <ScopeFields :value="value" :names="names" :codes="value.apiCodes" @change="update($event)" />
  </FormSection>
  <FormSection :title="t('security')" icon="lucide:lock">
    <a-form-item class="field-wide" :label="t('ipAllowlist')" :extra="t('ipAllowlistHelp')">
      <a-textarea
        :value="allowlistText"
        :rows="3"
        dir="ltr"
        :placeholder="t('ipAllowlistPlaceholder')"
        @change="updateAllowlist(($event.target as HTMLTextAreaElement).value)"
      />
    </a-form-item>
    <a-form-item :label="t('ipAllowlistRequired')">
      <a-switch
        :checked="value.ipAllowlistRequired"
        @change="update({ ipAllowlistRequired: Boolean($event) })"
      />
    </a-form-item>
    <a-form-item :label="t('rateLimitPerMinute')" :extra="t('rateLimitHelp')">
      <a-input-number
        :value="value.rateLimitPerMinute"
        :min="1"
        :max="6000"
        :precision="0"
        class="w-full"
        @change="update({ rateLimitPerMinute: Number($event) || 6000 })"
      />
    </a-form-item>
    <a-form-item :label="t('dailyQuota')" :extra="t('dailyQuotaHelp')">
      <a-input-number
        :value="value.dailyQuota"
        :min="0"
        :max="8640000"
        :precision="0"
        class="w-full"
        @change="update({ dailyQuota: Number($event) || 0 })"
      />
    </a-form-item>
  </FormSection>
</template>
<style scoped>
.grant-api-options {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
</style>
