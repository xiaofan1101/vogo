<script setup lang="ts">
import type { IdentityKind } from '#/api/system/identity-source';

import { computed, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { testIdentitySourceApi } from '#/api/system/identity-source';
import { useModalSubmit } from '#/composables/use-modal-submit';
import { $t } from '#/locales';

defineOptions({ name: 'IdentityConnectionTestDialog' });

const props = defineProps<{
  dataOnly: boolean;
  kind: IdentityKind;
  loginOnly: boolean;
  sourceId: string;
}>();
const open = defineModel<boolean>('open', { default: false });
const t = (key: string) => $t(`identity.${key}`);

const { modalProps, submit, submitting } = useModalSubmit(open, test, () => props.sourceId);
const testUser = ref('');
const testPassword = ref('');
watch([open, () => props.sourceId, () => props.kind], () => {
  testUser.value = '';
  testPassword.value = '';
});
const actionText = computed(() => {
  if (props.loginOnly) return t('protocolTest');
  return t(props.dataOnly ? 'directoryTest' : 'test');
});

async function test() {
  const id = props.sourceId;
  const params =
    props.kind === 'ldap' ? { id, username: testUser.value, password: testPassword.value } : { id };
  // 不等响应再清理，避免收起后清掉另一个身份源刚填写的密码。
  testPassword.value = '';
  const result = await testIdentitySourceApi(params);
  message.success(result.message);
}
</script>

<template>
  <a-modal
    centered
    v-model:open="open"
    :title="actionText"
    v-bind="modalProps"
    :ok-text="actionText"
    @ok="submit"
  >
    <a-alert class="mb-4" :message="t(dataOnly ? 'hrTestHint' : 'testHint')" type="info" />
    <a-form v-if="kind === 'ldap'" :disabled="submitting" layout="vertical">
      <a-form-item :label="t('username')">
        <a-input v-model:value="testUser" autocomplete="off" />
      </a-form-item>
      <a-form-item :label="t('password')">
        <a-input-password v-model:value="testPassword" autocomplete="new-password" />
      </a-form-item>
    </a-form>
  </a-modal>
</template>
