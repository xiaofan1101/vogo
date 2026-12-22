<script setup lang="ts">
import type { AgentManagerApi } from '#/api/agent-manager';

import { computed, onMounted, reactive, ref } from 'vue';

import { formatDateTime } from '@vben/utils';

import { message } from 'ant-design-vue';

import {
  getPlatformGatewayCertificateApi,
  updatePlatformGatewayCertificateApi,
} from '#/api/agent-manager';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import { $t } from '#/locales';
import { agentGatewayReasonText } from '#/utils/agent-gateway-reason';
import { certificateDaysLeft } from '#/utils/certificate-expiry';
import { validateEditorForm } from '#/utils/validate-editor-form';

defineOptions({ name: 'AgentGatewayCertificatePanel' });

const gatewayCertificate = ref<AgentManagerApi.PlatformGatewayCertificateStatus>();

const gatewayCertificateDaysLeft = computed(() =>
  certificateDaysLeft(gatewayCertificate.value?.notAfter),
);

const gatewayCertificateEditorOpen = ref(false);

const gatewayCertificateLoading = ref(false);

const gatewayCertificateSaving = ref(false);

const gatewayCertificateError = ref('');

const gatewayCertificateFormRef = ref();

const gatewayCertificateForm = reactive<AgentManagerApi.PlatformGatewayCertificateSaveParams>({
  certificatePem: '',
  privateKeyPem: '',
});

function gatewayCertificateSourceText(source: string) {
  return ['database', 'file', 'none'].includes(source)
    ? $t(`agent-manager.gatewayCertificate.sources.${source}`)
    : $t('agent-manager.gatewayCertificate.sources.unknown', { source });
}

function gatewayCertificateTrustStatusText(status: string) {
  return status === 'operator_verification_required'
    ? $t('agent-manager.gatewayCertificate.trustStatuses.operator_verification_required')
    : $t('agent-manager.gatewayCertificate.trustStatuses.unknown');
}

function gatewayCertificateTrustRequirementText(requirement: string) {
  return requirement === 'certificate_chain_must_match_embedded_agent_server_root'
    ? $t(
        'agent-manager.gatewayCertificate.trustRequirements.certificate_chain_must_match_embedded_agent_server_root',
      )
    : $t('agent-manager.gatewayCertificate.trustRequirements.unknown');
}

async function loadGatewayCertificate() {
  gatewayCertificateLoading.value = true;
  gatewayCertificateError.value = '';
  try {
    gatewayCertificate.value = await getPlatformGatewayCertificateApi();
  } catch {
    gatewayCertificateError.value = $t('agent-manager.gatewayCertificate.loadFailed');
  } finally {
    gatewayCertificateLoading.value = false;
  }
}

function editGatewayCertificate() {
  gatewayCertificateForm.certificatePem = '';
  gatewayCertificateForm.privateKeyPem = '';
  gatewayCertificateEditorOpen.value = true;
}

function clearGatewayCertificateForm() {
  gatewayCertificateForm.certificatePem = '';
  gatewayCertificateForm.privateKeyPem = '';
}

async function saveGatewayCertificate() {
  if (!(await validateEditorForm(gatewayCertificateFormRef.value))) return;
  gatewayCertificateSaving.value = true;
  try {
    const saved = await updatePlatformGatewayCertificateApi({
      ...gatewayCertificateForm,
    });
    gatewayCertificate.value = saved;
    gatewayCertificateForm.certificatePem = '';
    gatewayCertificateForm.privateKeyPem = '';
    gatewayCertificateEditorOpen.value = false;
    if (saved.ready && saved.running) {
      message.success($t('agent-manager.gatewayCertificate.saved'));
    } else {
      const reason = saved.reason
        ? agentGatewayReasonText(saved.reason)
        : $t('agent-manager.gatewayCertificate.notRunningAfterSave');
      message.warning(
        $t('agent-manager.gatewayCertificate.savedButInactive', {
          reason,
        }),
      );
    }
  } finally {
    gatewayCertificateSaving.value = false;
  }
}

onMounted(loadGatewayCertificate);
</script>
<template>
  <a-alert
    class="mb-4"
    :description="$t('agent-manager.gatewayCertificate.fullchainRequirement')"
    :message="$t('agent-manager.gatewayCertificate.trustTitle')"
    show-icon
    type="warning"
  />
  <a-alert
    v-if="gatewayCertificateError"
    class="mb-4"
    :message="gatewayCertificateError"
    show-icon
    type="error"
  />
  <a-spin :spinning="gatewayCertificateLoading">
    <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
      <div>
        <a-tag :color="gatewayCertificate?.ready ? 'green' : 'orange'">
          {{
            gatewayCertificate?.ready
              ? $t('agent-manager.gatewayCertificate.ready')
              : $t('agent-manager.gatewayCertificate.notReady')
          }}
        </a-tag>
        <a-tag :color="gatewayCertificate?.running ? 'green' : 'default'">
          {{
            gatewayCertificate?.running
              ? $t('agent-manager.gatewayCertificate.running')
              : $t('agent-manager.gatewayCertificate.notRunning')
          }}
        </a-tag>
      </div>
      <a-space>
        <a-button :loading="gatewayCertificateLoading" @click="loadGatewayCertificate">
          {{ $t('agent-manager.common.refresh') }}
        </a-button>
        <a-button type="primary" @click="editGatewayCertificate">
          {{
            gatewayCertificate?.configured
              ? $t('agent-manager.gatewayCertificate.replace')
              : $t('agent-manager.gatewayCertificate.configure')
          }}
        </a-button>
      </a-space>
    </div>
    <a-alert
      v-if="gatewayCertificateDaysLeft !== undefined"
      class="mb-4"
      data-test="gateway-certificate-expiry"
      :message="
        gatewayCertificateDaysLeft > 0
          ? $t('agent-manager.gatewayCertificate.expiringNotice', {
              days: gatewayCertificateDaysLeft,
            })
          : $t('agent-manager.gatewayCertificate.expiredNotice')
      "
      show-icon
      :type="gatewayCertificateDaysLeft > 0 ? 'warning' : 'error'"
    />
    <a-alert
      v-if="gatewayCertificate?.reason"
      class="mb-4"
      :message="agentGatewayReasonText(gatewayCertificate.reason)"
      show-icon
      type="warning"
    />
    <a-descriptions bordered :column="2" size="small">
      <a-descriptions-item :label="$t('agent-manager.gatewayCertificate.configured')">
        {{
          gatewayCertificate?.configured
            ? $t('agent-manager.common.yes')
            : $t('agent-manager.common.no')
        }}
      </a-descriptions-item>
      <a-descriptions-item :label="$t('agent-manager.gatewayCertificate.source')">
        {{ gatewayCertificateSourceText(gatewayCertificate?.source || 'none') }}
      </a-descriptions-item>
      <a-descriptions-item :label="$t('agent-manager.gatewayCertificate.address')">
        <span class="font-mono">{{ gatewayCertificate?.address || '-' }}</span>
      </a-descriptions-item>
      <a-descriptions-item :label="$t('agent-manager.gatewayCertificate.subject')">
        {{ gatewayCertificate?.subject || '-' }}
      </a-descriptions-item>
      <a-descriptions-item :label="$t('agent-manager.gatewayCertificate.fingerprint')">
        <a-typography-text v-if="gatewayCertificate?.fingerprint" class="break-all" code copyable>
          {{ gatewayCertificate.fingerprint }}
        </a-typography-text>
        <span v-else>-</span>
      </a-descriptions-item>
      <a-descriptions-item :label="$t('agent-manager.gatewayCertificate.rootFingerprint')">
        <a-typography-text
          v-if="gatewayCertificate?.rootFingerprint"
          class="break-all"
          code
          copyable
        >
          {{ gatewayCertificate.rootFingerprint }}
        </a-typography-text>
        <span v-else>-</span>
      </a-descriptions-item>
      <a-descriptions-item :label="$t('agent-manager.gatewayCertificate.chainCount')">
        {{ gatewayCertificate?.chainCertificateCount ?? '-' }}
      </a-descriptions-item>
      <a-descriptions-item :label="$t('agent-manager.gatewayCertificate.chainVerified')">
        <a-tag :color="gatewayCertificate?.chainVerified ? 'green' : 'orange'">
          {{
            gatewayCertificate?.chainVerified
              ? $t('agent-manager.common.yes')
              : $t('agent-manager.common.no')
          }}
        </a-tag>
      </a-descriptions-item>
      <a-descriptions-item :label="$t('agent-manager.gatewayCertificate.trustStatus')">
        {{ gatewayCertificateTrustStatusText(gatewayCertificate?.trustStatus || '') }}
      </a-descriptions-item>
      <a-descriptions-item :label="$t('agent-manager.gatewayCertificate.trustRequirement')">
        {{ gatewayCertificateTrustRequirementText(gatewayCertificate?.trustRequirement || '') }}
      </a-descriptions-item>
      <a-descriptions-item :label="$t('agent-manager.gatewayCertificate.validity')">
        {{ formatDateTime(gatewayCertificate?.notBefore) || '-' }} —
        {{ formatDateTime(gatewayCertificate?.notAfter) || '-' }}
      </a-descriptions-item>
      <a-descriptions-item :label="$t('agent-manager.common.updatedAt')">
        {{ formatDateTime(gatewayCertificate?.updatedAt) || '-' }}
      </a-descriptions-item>
    </a-descriptions>
    <a-alert
      v-if="gatewayCertificate?.rootFingerprint"
      class="mt-4"
      :description="
        $t('agent-manager.gatewayCertificate.verifyRootFingerprint', {
          fingerprint: gatewayCertificate.rootFingerprint,
        })
      "
      :message="$t('agent-manager.gatewayCertificate.operatorVerification')"
      show-icon
      type="info"
    />
  </a-spin>

  <FormDrawer
    icon="lucide:file-key-2"
    v-model:open="gatewayCertificateEditorOpen"
    @after-close="clearGatewayCertificateForm"
    :confirm-loading="gatewayCertificateSaving"
    :title="
      gatewayCertificate?.configured
        ? $t('agent-manager.gatewayCertificate.replace')
        : $t('agent-manager.gatewayCertificate.configure')
    "
    @ok="saveGatewayCertificate"
  >
    <a-alert
      class="mb-4"
      :description="$t('agent-manager.gatewayCertificate.saveWarning')"
      :message="$t('agent-manager.gatewayCertificate.fullchainRequirement')"
      show-icon
      type="warning"
    />
    <a-form ref="gatewayCertificateFormRef" layout="vertical" :model="gatewayCertificateForm">
      <FormSection>
        <a-form-item
          class="field-wide"
          :label="$t('agent-manager.gatewayCertificate.certificatePem')"
          name="certificatePem"
          :rules="[{ required: true }]"
        >
          <a-textarea
            v-model:value="gatewayCertificateForm.certificatePem"
            class="font-mono"
            :placeholder="$t('agent-manager.gatewayCertificate.certificatePemPlaceholder')"
            :rows="10"
          />
        </a-form-item>
        <a-form-item
          class="field-wide"
          :label="$t('agent-manager.gatewayCertificate.privateKeyPem')"
          name="privateKeyPem"
          :rules="[{ required: true }]"
        >
          <a-textarea
            v-model:value="gatewayCertificateForm.privateKeyPem"
            autocomplete="off"
            class="font-mono"
            :placeholder="$t('agent-manager.gatewayCertificate.privateKeyPemPlaceholder')"
            :rows="8"
          />
        </a-form-item>
      </FormSection>
    </a-form>
  </FormDrawer>
</template>
