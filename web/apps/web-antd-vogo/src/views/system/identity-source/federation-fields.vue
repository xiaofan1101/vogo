<script setup lang="ts">
import type { IdentityConfig, IdentityKind } from '#/api/system/identity-source';

import { computed } from 'vue';

import { $t } from '#/locales';

defineOptions({ name: 'IdentityFederationFields' });
const props = defineProps<{ hasSecret?: boolean; kind: IdentityKind }>();
const config = defineModel<IdentityConfig>('config', { required: true });
const federation = computed(() => config.value.federation);
const saml = computed(() => props.kind === 'saml');
const t = (key: string) => $t(`identity.${key}`);
const claimFields = ['subject', 'username', 'name', 'email', 'phone', 'groups', 'active'] as const;
const endpointFields = ['authorizationUrl', 'tokenUrl', 'userInfoUrl'] as const;
</script>

<template>
  <template v-if="federation">
    <div class="mb-4 flex items-center justify-between">
      <a-tag>{{ t('loginOnly') }}</a-tag>
      <a-popover trigger="click" placement="bottomRight">
        <template #content>
          <p class="max-w-[420px] whitespace-pre-line">{{ t(`federationHelp.${kind}`) }}</p>
        </template>
        <a-button type="link">{{ t('integrationHelp') }}</a-button>
      </a-popover>
    </div>
    <div class="grid gap-x-5 sm:grid-cols-2">
      <a-form-item :label="t(saml ? 'samlSPId' : 'oidcClientId')" :required="!saml">
        <a-input v-model:value="config.appId" :placeholder="saml ? t('samlAutoGenerate') : ''" />
      </a-form-item>
      <a-form-item v-if="kind !== 'oauth2'" :label="t(saml ? 'samlIdpId' : 'issuerUrl')" required>
        <a-input v-model:value="config.issuerUrl" />
      </a-form-item>
    </div>
    <template v-if="saml">
      <a-form-item :label="t('samlSSOUrl')" required>
        <a-input
          v-model:value="federation.saml.ssoUrl"
          placeholder="https://sso.example.com/saml/login"
        />
      </a-form-item>
      <a-form-item :label="t('samlACSUrl')" required>
        <a-input v-model:value="federation.saml.acsUrl" />
      </a-form-item>
      <a-form-item :label="t('samlIdpCert')" required>
        <a-textarea
          v-model:value="federation.saml.idpCert"
          :rows="4"
          placeholder="-----BEGIN CERTIFICATE-----"
        />
      </a-form-item>
      <a-form-item :label="t('samlNameIdFormat')">
        <a-select
          v-model:value="federation.saml.nameIdFormat"
          :options="[
            { value: 'persistent', label: 'Persistent' },
            { value: 'unspecified', label: 'Unspecified' },
            { value: 'emailAddress', label: 'Email address' },
          ]"
        />
      </a-form-item>
    </template>
    <template v-else>
      <template v-if="kind === 'oauth2'">
        <a-form-item v-for="key in endpointFields" :key="key" :label="t(key)" required>
          <a-input v-model:value="federation[key]" />
        </a-form-item>
      </template>
      <a-form-item :label="t('tokenAuthMethod')">
        <a-select
          v-model:value="federation.tokenAuthMethod"
          :options="[
            { value: 'client_secret_basic', label: 'client_secret_basic' },
            { value: 'client_secret_post', label: 'client_secret_post' },
            { value: 'none', label: t('publicClientPKCE') },
          ]"
          @change="config.secret = ''"
        />
      </a-form-item>
      <a-form-item
        v-if="federation.tokenAuthMethod !== 'none'"
        :label="t('oidcClientSecret')"
        :required="!hasSecret"
      >
        <a-input-password
          v-model:value="config.secret"
          autocomplete="new-password"
          :placeholder="hasSecret ? t('keepSecret') : ''"
        />
      </a-form-item>
      <a-form-item :label="t('scopes')">
        <a-select v-model:value="federation.scopes" mode="tags" :token-separators="[' ', ',']" />
      </a-form-item>
    </template>
    <a-form-item :label="t(saml ? 'samlReturnUrl' : 'redirectUrl')" required>
      <a-input v-model:value="config.redirectUrl" />
    </a-form-item>
    <a-collapse ghost class="mb-4">
      <a-collapse-panel v-if="kind === 'oidc'" key="endpoints" :header="t('oidcEndpointOverrides')">
        <p class="mb-4 text-muted-foreground">{{ t('oidcEndpointHint') }}</p>
        <a-form-item
          v-for="key in [...endpointFields, 'jwksUrl'] as const"
          :key="key"
          :label="t(key)"
        >
          <a-input v-model:value="federation[key]" />
        </a-form-item>
      </a-collapse-panel>
      <a-collapse-panel key="claims" :header="t('claimMapping')">
        <p class="mb-4 text-muted-foreground">
          {{ t(saml ? 'samlMappingHint' : 'jsonMappingHint') }}
        </p>
        <div class="grid gap-x-5 sm:grid-cols-2">
          <a-form-item
            v-for="key in claimFields"
            :key="key"
            :label="t(`claims.${key}`)"
            :required="key === 'subject' && kind === 'oauth2'"
          >
            <a-input
              v-model:value="federation.fields[key]"
              :disabled="kind === 'oidc' && key === 'subject' ? true : undefined"
            />
          </a-form-item>
          <a-form-item v-if="federation.fields.active" :label="t('claims.activeValue')" required>
            <a-input v-model:value="federation.fields.activeValue" />
          </a-form-item>
        </div>
      </a-collapse-panel>
      <a-collapse-panel v-if="saml" key="certificate" :header="t('samlSPCertificate')">
        <p class="mb-4 text-muted-foreground">{{ t('samlCertificateHint') }}</p>
        <a-form-item :label="t('samlCertificate')">
          <a-textarea
            v-model:value="federation.saml.certificate"
            :rows="4"
            placeholder="-----BEGIN CERTIFICATE-----"
          />
        </a-form-item>
        <a-form-item :label="t('samlPrivateKey')">
          <a-textarea
            v-model:value="config.secret"
            :rows="3"
            autocomplete="off"
            :placeholder="hasSecret ? t('keepSecret') : t('samlAutoGenerate')"
          />
        </a-form-item>
      </a-collapse-panel>
    </a-collapse>
  </template>
</template>
