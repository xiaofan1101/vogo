<script setup lang="ts">
import type { LockScreenApi } from '#/api/core/lock-screen';

import { computed, onMounted, reactive, ref } from 'vue';

import { message } from 'ant-design-vue';

import { getLockScreenPreferencesApi, saveLockScreenPreferencesApi } from '#/api/core/lock-screen';
import LockScreenImagePicker from '#/components/lock-screen-image-picker.vue';
import { $t } from '#/locales';

defineOptions({ name: 'ProfileLockScreenSetting' });

const INTERVALS = [10, 30, 60, 300] as const;
const DEFAULT_COLOR = '#1677ff';

const loaded = ref(false);
const saving = ref(false);
const allowed = ref(false);
const custom = ref(false);
const settings = reactive<LockScreenApi.Settings>({
  color: '',
  imageId: '',
  intervalSeconds: 30,
  mode: 'theme',
  playMode: 'sequential',
});

const modeOptions = computed(() => [
  { label: $t('system.texts.lockScreenModeTheme'), value: 'theme' },
  { label: $t('system.texts.lockScreenModeColor'), value: 'color' },
  { label: $t('system.texts.lockScreenModeGallery'), value: 'gallery' },
]);
const playModeOptions = computed(() => [
  { label: $t('system.texts.lockScreenPlaySequential'), value: 'sequential' },
  { label: $t('system.texts.lockScreenPlayRandom'), value: 'random' },
  { label: $t('system.texts.lockScreenPlayFixed'), value: 'fixed' },
]);
const intervalOptions = computed(() =>
  INTERVALS.map((value) => ({ label: $t(`system.texts.lockScreenInterval${value}`), value })),
);

onMounted(async () => {
  try {
    const preferences = await getLockScreenPreferencesApi();
    allowed.value = preferences.allowUserOverride;
    custom.value = preferences.user !== null;
    Object.assign(settings, preferences.user ?? preferences.tenant);
  } finally {
    loaded.value = true;
  }
});

async function save() {
  saving.value = true;
  try {
    await saveLockScreenPreferencesApi(custom.value ? { ...settings } : null);
    message.success($t('core.profile.lockScreenSaved'));
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <div v-if="loaded" class="profile-lock-screen">
    <a-alert
      v-if="!allowed"
      :message="$t('core.profile.lockScreenManagedByAdmin')"
      show-icon
      type="info"
    />
    <a-form v-else :label-col="{ span: 5 }" :wrapper-col="{ span: 17 }">
      <a-form-item :label="$t('core.profile.lockScreenSource')">
        <a-radio-group v-model:value="custom">
          <a-radio :value="false">{{ $t('core.profile.lockScreenFollowTenant') }}</a-radio>
          <a-radio :value="true">{{ $t('core.profile.lockScreenCustom') }}</a-radio>
        </a-radio-group>
      </a-form-item>
      <template v-if="custom">
        <a-form-item :label="$t('system.texts.lockScreenBackgroundMode')">
          <a-radio-group v-model:value="settings.mode" :options="modeOptions" />
        </a-form-item>
        <a-form-item
          v-if="settings.mode === 'color'"
          :label="$t('system.texts.lockScreenBackgroundColor')"
        >
          <input
            :aria-label="$t('system.texts.lockScreenBackgroundColor')"
            :value="settings.color || DEFAULT_COLOR"
            class="profile-lock-screen__color"
            type="color"
            @input="(event) => (settings.color = (event.target as HTMLInputElement).value)"
          />
        </a-form-item>
        <template v-if="settings.mode === 'gallery'">
          <a-form-item :label="$t('system.texts.lockScreenPlayMode')">
            <a-select
              v-model:value="settings.playMode"
              :options="playModeOptions"
              class="profile-lock-screen__select"
            />
          </a-form-item>
          <a-form-item
            v-if="settings.playMode !== 'fixed'"
            :label="$t('system.texts.lockScreenIntervalSeconds')"
          >
            <a-select
              v-model:value="settings.intervalSeconds"
              :options="intervalOptions"
              class="profile-lock-screen__select"
            />
          </a-form-item>
          <a-form-item v-else :label="$t('system.texts.lockScreenImage')">
            <LockScreenImagePicker v-model="settings.imageId" />
          </a-form-item>
        </template>
      </template>
      <a-form-item :wrapper-col="{ offset: 5, span: 17 }">
        <a-button :loading="saving" type="primary" @click="save">
          {{ $t('system.texts.save') }}
        </a-button>
      </a-form-item>
    </a-form>
  </div>
</template>

<style scoped>
.profile-lock-screen {
  max-width: 48rem;
}

.profile-lock-screen__color {
  width: 3rem;
  height: 2rem;
  padding: 0;
  cursor: pointer;
  background: transparent;
  border: 1px solid hsl(var(--border));
  border-radius: var(--radius);
}

.profile-lock-screen__select {
  width: 12rem;
}
</style>
