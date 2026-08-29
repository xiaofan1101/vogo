<script lang="ts" setup>
import type { AgentManagerApi } from '#/api/agent-manager';

import { computed } from 'vue';

import { $t } from '#/locales';

import { authDefinition, authMethods, kmsFields, secretProviders } from './secret-setting-options';

defineOptions({ name: 'AgentSecretSettingsEditor' });

const props = defineProps<{
  configurationId?: string;
  modelValue: AgentManagerApi.SecretSettingSaveParams[];
  testingKey?: string;
}>();
const emit = defineEmits<{
  test: [value: AgentManagerApi.SecretSettingSaveParams];
  'update:modelValue': [value: AgentManagerApi.SecretSettingSaveParams[]];
}>();

const items = computed(() => props.modelValue ?? []);
const providerOptions = computed(() =>
  secretProviders.map((value) => ({
    label: $t(`agent-manager.secret.providers.${value}`),
    value,
  })),
);

function replace(index: number, value: AgentManagerApi.SecretSettingSaveParams) {
  const next = items.value.map((item, itemIndex) => (itemIndex === index ? value : item));
  emit('update:modelValue', next);
}

function add() {
  emit('update:modelValue', [
    ...items.value,
    {
      authConfigured: false,
      configured: false,
      key: '',
      provider: 'plaintext',
    },
  ]);
}

function remove(index: number) {
  emit(
    'update:modelValue',
    items.value.filter((_, itemIndex) => itemIndex !== index),
  );
}

function updateMetadata(index: number, key: string, value: unknown) {
  const current = items.value[index];
  if (!current) return;
  const next = { ...current } as Record<string, unknown>;
  next[key] = value;
  replace(index, next as unknown as AgentManagerApi.SecretSettingSaveParams);
}

function updateAuth(index: number, key: string, value: unknown) {
  const current = items.value[index];
  if (!current) return;
  replace(index, {
    ...current,
    authConfigured: false,
    authConfig: { ...current.authConfig, [key]: String(value ?? '') },
  });
}

function changeProvider(index: number, provider: AgentManagerApi.SecretProvider) {
  replace(index, {
    authConfigured: false,
    authConfig: {},
    authMethod: provider === 'plaintext' ? undefined : authMethods[provider][0]?.value,
    configured: false,
    key: items.value[index]?.key ?? '',
    provider,
  });
}

function changeAuthMethod(index: number, authMethod: string) {
  const current = items.value[index];
  if (!current) return;
  replace(index, {
    ...current,
    authConfigured: false,
    authConfig: {},
    authMethod,
  });
}

function methodOptions(provider: AgentManagerApi.SecretProvider) {
  if (provider === 'plaintext') return [];
  return authMethods[provider].map((item) => ({
    label: $t(`agent-manager.secret.authMethods.${item.value}`),
    value: item.value,
  }));
}

function test(item: AgentManagerApi.SecretSettingSaveParams) {
  emit('test', item);
}
</script>

<template>
  <div>
    <a-alert
      class="mb-3"
      :description="$t('agent-manager.secret.securityDescription')"
      :message="$t('agent-manager.secret.securityTitle')"
      show-icon
      type="info"
    />
    <div class="space-y-3">
      <a-card v-for="(item, index) in items" :key="`${index}:${item.key}`" size="small">
        <template #title>
          <span>{{ item.key || $t('agent-manager.secret.unnamed') }}</span>
          <a-tag v-if="item.configured" class="ml-2" color="green">
            {{ $t('agent-manager.secret.configured') }}
          </a-tag>
        </template>
        <template #extra>
          <a-button danger size="small" type="link" @click="remove(index)">
            {{ $t('agent-manager.common.delete') }}
          </a-button>
        </template>

        <div class="grid grid-cols-1 gap-x-4 md:grid-cols-2">
          <a-form-item :label="$t('agent-manager.secret.key')" required>
            <a-input
              :maxlength="128"
              :value="item.key"
              @update:value="(value: string) => updateMetadata(index, 'key', value)"
            />
          </a-form-item>
          <a-form-item :label="$t('agent-manager.secret.provider')" required>
            <a-select
              :options="providerOptions"
              :value="item.provider"
              @update:value="
                (value: AgentManagerApi.SecretProvider) => changeProvider(index, value)
              "
            />
          </a-form-item>
        </div>

        <template v-if="item.provider === 'plaintext'">
          <a-form-item
            :label="$t('agent-manager.secret.plaintextValue')"
            :required="!item.configured"
          >
            <a-input-password
              :placeholder="
                item.configured
                  ? $t('agent-manager.secret.keepPlaceholder')
                  : $t('agent-manager.secret.plaintextPlaceholder')
              "
              :value="item.value"
              @update:value="(value: string) => updateMetadata(index, 'value', value)"
            />
          </a-form-item>
          <div class="mb-3 text-xs text-muted-foreground">
            {{ $t('agent-manager.secret.plaintextHint') }}
          </div>
        </template>

        <template v-else>
          <a-form-item :label="$t('agent-manager.secret.ciphertext')" required>
            <a-textarea
              class="font-mono"
              :placeholder="$t('agent-manager.secret.ciphertextPlaceholder')"
              :rows="3"
              :value="item.ciphertext"
              @update:value="(value: string) => updateMetadata(index, 'ciphertext', value)"
            />
          </a-form-item>
          <div class="grid grid-cols-1 gap-x-4 md:grid-cols-2">
            <a-form-item
              v-for="field in kmsFields[item.provider]"
              :key="field.key"
              :label="$t(`agent-manager.secret.fields.${field.key}`)"
              :required="field.required"
            >
              <a-input
                :value="item[field.key as keyof typeof item]"
                @update:value="(value: string) => updateMetadata(index, field.key, value)"
              />
            </a-form-item>
          </div>
          <a-alert
            v-if="item.provider === 'azure'"
            class="mb-3"
            :message="$t('agent-manager.secret.azureVaultOnlyHint')"
            show-icon
            type="info"
          />
          <div class="mb-3 flex flex-wrap items-center justify-between gap-3">
            <span class="text-xs text-muted-foreground">
              {{ $t('agent-manager.secret.testSavedHint') }}
            </span>
            <a-button
              :disabled="!configurationId || !item.configured || !item.key"
              :loading="testingKey === item.key"
              size="small"
              @click="test(item)"
            >
              {{ $t('agent-manager.secret.testAuthenticationAndDecryption') }}
            </a-button>
          </div>

          <a-divider orientation="left">{{ $t('agent-manager.secret.authentication') }}</a-divider>
          <a-alert
            class="mb-3"
            :message="$t('agent-manager.secret.explicitAuthOnlyHint')"
            show-icon
            type="warning"
          />
          <a-form-item :label="$t('agent-manager.secret.authMethod')" required>
            <a-select
              :options="methodOptions(item.provider)"
              :placeholder="$t('agent-manager.secret.authMethodPlaceholder')"
              :value="item.authMethod"
              @update:value="(value: string) => changeAuthMethod(index, value)"
            />
          </a-form-item>
          <a-alert
            v-if="item.provider === 'gcp'"
            class="mb-3"
            :message="$t('agent-manager.secret.gcpServiceAccountOnlyHint')"
            show-icon
            type="info"
          />
          <a-alert
            v-if="item.authConfigured"
            class="mb-3"
            :message="$t('agent-manager.secret.authKeepHint')"
            show-icon
            type="success"
          />
          <div class="grid grid-cols-1 gap-x-4 md:grid-cols-2">
            <a-form-item
              v-for="field in authDefinition(item.provider, item.authMethod)?.fields ?? []"
              :key="field.key"
              :label="$t(`agent-manager.secret.fields.${field.key}`)"
              :required="field.required && !item.authConfigured"
            >
              <a-textarea
                v-if="field.kind === 'textarea'"
                :placeholder="item.authConfigured ? $t('agent-manager.secret.keepPlaceholder') : ''"
                :rows="4"
                :value="item.authConfig?.[field.key]"
                @update:value="(value: string) => updateAuth(index, field.key, value)"
              />
              <a-input-password
                v-else-if="field.kind === 'password'"
                :placeholder="item.authConfigured ? $t('agent-manager.secret.keepPlaceholder') : ''"
                :value="item.authConfig?.[field.key]"
                @update:value="(value: string) => updateAuth(index, field.key, value)"
              />
              <a-input-number
                v-else-if="field.kind === 'number'"
                :min="1"
                :value="Number(item.authConfig?.[field.key] || 0) || undefined"
                @update:value="(value: number) => updateAuth(index, field.key, value)"
              />
              <a-input
                v-else
                :placeholder="item.authConfigured ? $t('agent-manager.secret.keepPlaceholder') : ''"
                :value="item.authConfig?.[field.key]"
                @update:value="(value: string) => updateAuth(index, field.key, value)"
              />
            </a-form-item>
          </div>
        </template>
      </a-card>
    </div>
    <a-button block class="mt-3" type="dashed" @click="add">
      {{ $t('agent-manager.secret.add') }}
    </a-button>
  </div>
</template>
