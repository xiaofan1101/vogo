<script setup lang="ts">
import type { UserApi } from '#/api/system/user';

import { computed, reactive, ref, watch } from 'vue';

import { useUserStore } from '@vben/stores';

import { message } from 'ant-design-vue';

import { getUserInfoApi } from '#/api';
import { updateCurrentUserProfileApi } from '#/api/system/user';
import { useDictOptions } from '#/composables/use-dict-options';
import { $t } from '#/locales';
import { StepUpInterrupted } from '#/utils/response-error-code';

defineOptions({ name: 'ProfileBase' });

const props = defineProps<{ profile?: UserApi.Profile }>();
const emit = defineEmits<{ saved: [] }>();

const userStore = useUserStore();
const formRef = ref();
const saving = ref(false);
const form = reactive<UserApi.ProfileUpdateParams>({
  email: '',
  gender: 0,
  phone: '',
  realName: '',
});

/** 身份源同步的账号：姓名和联系方式以目录为准，不能在这里修改。 */
const directoryManaged = computed(() =>
  Boolean(props.profile?.identitySourceId && props.profile.identitySourceId !== '0'),
);

const genderOptions = useDictOptions(() => 'sys_user_gender');

const rules = computed(() => ({
  email: [{ message: $t('core.profile.emailInvalid'), trigger: 'blur', type: 'email' as const }],
}));

watch(
  () => props.profile,
  (profile) => {
    if (!profile) return;
    Object.assign(form, {
      email: profile.email,
      gender: profile.gender,
      phone: profile.phone,
      realName: profile.realName,
    });
  },
  { immediate: true },
);

async function handleSubmit() {
  try {
    await formRef.value?.validate();
  } catch {
    // 校验失败时表单已在字段下方提示，不再继续保存。
    return;
  }
  saving.value = true;
  try {
    await updateCurrentUserProfileApi({
      email: form.email.trim(),
      gender: form.gender,
      phone: form.phone.trim(),
      realName: form.realName.trim(),
    });
    userStore.setUserInfo(await getUserInfoApi());
    message.success($t('core.profile.profileUpdated'));
    emit('saved');
  } catch (error) {
    if (!(error instanceof StepUpInterrupted)) throw error;
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <a-alert
    v-if="directoryManaged"
    class="mb-5"
    show-icon
    type="info"
    :message="$t('identity.managedProfile')"
  />
  <a-form
    ref="formRef"
    class="profile-base-form"
    layout="vertical"
    :model="form"
    :rules="rules"
    @finish="handleSubmit"
  >
    <a-row :gutter="24">
      <a-col :xs="24" :xl="12">
        <a-form-item :label="$t('core.profile.name')" name="realName">
          <a-input
            v-model:value="form.realName"
            :disabled="directoryManaged"
            :maxlength="64"
            :placeholder="$t('core.profile.namePlaceholder')"
          />
        </a-form-item>
      </a-col>
      <a-col :xs="24" :xl="12">
        <a-form-item :label="$t('core.profile.gender')" name="gender">
          <a-radio-group v-model:value="form.gender">
            <a-radio v-for="item in genderOptions" :key="item.value" :value="Number(item.value)">
              {{ item.label }}
            </a-radio>
          </a-radio-group>
        </a-form-item>
      </a-col>
      <a-col :xs="24" :xl="12">
        <a-form-item :label="$t('core.profile.email')" name="email">
          <a-input
            v-model:value="form.email"
            :disabled="directoryManaged"
            :maxlength="128"
            :placeholder="$t('core.profile.emailPlaceholder')"
          />
        </a-form-item>
      </a-col>
      <a-col :xs="24" :xl="12">
        <a-form-item :label="$t('core.profile.phone')" name="phone">
          <a-input
            v-model:value="form.phone"
            :disabled="directoryManaged"
            :maxlength="20"
            :placeholder="$t('core.profile.phonePlaceholder')"
          />
        </a-form-item>
      </a-col>
    </a-row>
    <a-button html-type="submit" type="primary" :loading="saving">
      {{ $t('core.profile.saveProfile') }}
    </a-button>
  </a-form>
</template>

<style scoped>
.profile-base-form {
  max-width: 880px;
}
</style>
