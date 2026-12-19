<script setup lang="ts">
import type { AgentManagerApi } from '#/api/agent-manager';

import { computed, reactive, ref, watch } from 'vue';

import { downloadFileFromBlob } from '@vben/utils';

import { message } from 'ant-design-vue';

import { downloadAgentPackageApi, getAgentPackageReadinessApi } from '#/api/agent-manager';
import { $t } from '#/locales';

defineOptions({ name: 'AgentPackageDialog' });
const props = defineProps<{ record?: AgentManagerApi.AgentConfiguration }>();
const packageDialogOpen = defineModel<boolean>('open', { default: false });

interface DownloadedPackageMetadata {
  fileName: string;
  sha256?: string;
  version?: string;
}

const readinessReasonCodes = new Set([
  'certificate_authority_missing',
  'certificate_authority_unavailable',
  'certificate_private_key_unavailable',
  'configuration_disabled',
  'configuration_not_found',
  'environment_unavailable',
  'no_available_target',
  'template_invalid',
  'template_missing',
]);

const packaging = ref(false);

const packageReadinessLoading = ref(false);

const packageReadinessError = ref('');

const packageReadiness = ref<AgentManagerApi.ConfigurationPackageReadiness>();

const downloadedPackageMetadata = ref<DownloadedPackageMetadata>();

const packageConfiguration = ref<AgentManagerApi.AgentConfiguration>();

const packageForm = reactive<AgentManagerApi.ConfigurationPackageParams>({
  activation: 'pending',
  arch: 'amd64',
  id: '',
  os: 'linux',
  validityMinutes: 30,
});

const availablePackageTargets = computed(
  () => packageReadiness.value?.targets.filter((target) => target.available) ?? [],
);

const selectedPackageTarget = computed(() =>
  availablePackageTargets.value.find(
    (target) => target.os === packageForm.os && target.arch === packageForm.arch,
  ),
);

const selectedPackageFileName = computed(() => {
  const configuration = packageConfiguration.value;
  if (!configuration) return '';
  const suffix = packageForm.os === 'windows' ? '.exe' : '';
  return `vogo-agent-task-${configuration.environmentCode}-${packageForm.os}-${packageForm.arch}${suffix}`;
});

const selectedPackageTargetKey = computed({
  get: () => `${packageForm.os}/${packageForm.arch}`,
  set: (value: string) => {
    const target = availablePackageTargets.value.find(
      (item) => `${item.os}/${item.arch}` === value,
    );
    if (!target) return;
    packageForm.os = target.os;
    packageForm.arch = target.arch;
  },
});

const packageReadinessReasons = computed(() => {
  const readiness = packageReadiness.value;
  if (!readiness) return [];
  return [
    ...readiness.reasons.map((reason) => ({
      key: `global:${reason}`,
      text: packageReasonText(reason),
    })),
    ...readiness.targets.flatMap((target) => {
      if (target.available || !target.reason) return [];
      return [
        {
          key: `${target.os}/${target.arch}:${target.reason}`,
          text: $t('agent-manager.configuration.targetReadinessReason', {
            reason: packageReasonText(target.reason),
            target: packageTargetLabel(target),
          }),
        },
      ];
    }),
  ];
});

const canDownloadPackage = computed(
  () =>
    !packageReadinessLoading.value &&
    !packageReadinessError.value &&
    !downloadedPackageMetadata.value &&
    Boolean(packageReadiness.value?.ready && selectedPackageTarget.value),
);

function packageTargetLabel(target: AgentManagerApi.ConfigurationPackageTarget) {
  const os = { darwin: 'macOS', linux: 'Linux', windows: 'Windows' }[target.os];
  return `${os} / ${target.arch.toUpperCase()}`;
}

function packageReasonText(reason: string) {
  const safeCode = /^[a-z0-9_]+$/.test(reason) ? reason : 'unknown';
  if (!readinessReasonCodes.has(safeCode)) {
    return $t('agent-manager.configuration.readinessReasonUnknown', { code: safeCode });
  }
  return $t(`agent-manager.configuration.readinessReasons.${safeCode}`);
}

function responseHeader(
  headers: AgentManagerApi.ConfigurationPackageDownloadResponse['headers'],
  name: string,
) {
  const value = headers.get?.(name) ?? headers[name] ?? headers[name.toLowerCase()];
  return typeof value === 'string' ? value.trim() : '';
}

function contentDispositionFileName(value: string) {
  if (!value) return '';
  const encoded = /filename\*=UTF-8''([^;]+)/i.exec(value)?.[1];
  const plain = /filename="?([^";]+)"?/i.exec(value)?.[1];
  let fileName = encoded || plain || '';
  if (encoded) {
    try {
      fileName = decodeURIComponent(encoded);
    } catch {
      fileName = '';
    }
  }
  return fileName.split(/[/\\]/).pop()?.trim() ?? '';
}

async function loadPackageReadiness(configurationId: string) {
  packageReadinessLoading.value = true;
  packageReadinessError.value = '';
  try {
    const readiness = await getAgentPackageReadinessApi(configurationId);
    packageReadiness.value = readiness;
    const firstTarget = readiness.targets.find((target) => target.available);
    if (firstTarget) {
      packageForm.os = firstTarget.os;
      packageForm.arch = firstTarget.arch;
    }
  } catch {
    packageReadinessError.value = $t('agent-manager.configuration.readinessLoadFailed');
  } finally {
    packageReadinessLoading.value = false;
  }
}

watch(packageDialogOpen, async (value) => {
  const item = props.record;
  if (!value || !item) return;
  packageConfiguration.value = item;
  packageReadiness.value = undefined;
  packageReadinessError.value = '';
  downloadedPackageMetadata.value = undefined;
  Object.assign(packageForm, {
    activation: 'pending',
    arch: 'amd64',
    id: item.id,
    os: 'linux',
    validityMinutes: 30,
  });
  await loadPackageReadiness(item.id);
});

async function downloadPackage() {
  const configuration = packageConfiguration.value;
  const target = selectedPackageTarget.value;
  if (!configuration || !target || !canDownloadPackage.value) return;
  packaging.value = true;
  try {
    const response = await downloadAgentPackageApi({ ...packageForm });
    const fileName =
      contentDispositionFileName(responseHeader(response.headers, 'content-disposition')) ||
      target.fileName ||
      selectedPackageFileName.value;
    downloadedPackageMetadata.value = {
      fileName,
      sha256: responseHeader(response.headers, 'x-vogo-agent-sha256') || undefined,
      version:
        responseHeader(response.headers, 'x-vogo-agent-version') ||
        target.version ||
        packageReadiness.value?.version,
    };
    downloadFileFromBlob({
      fileName,
      source: response.data,
    });
    message.success($t('agent-manager.configuration.packageDownloaded'));
  } finally {
    packaging.value = false;
  }
}
</script>
<template>
  <a-modal
    centered
    v-model:open="packageDialogOpen"
    :confirm-loading="packaging"
    :ok-button-props="{ disabled: !canDownloadPackage }"
    :ok-text="$t('agent-manager.configuration.downloadPackage')"
    :title="$t('agent-manager.configuration.downloadPackage')"
    width="720px"
    @ok="downloadPackage"
  >
    <a-alert
      class="mb-4"
      :description="$t('agent-manager.configuration.packageHint')"
      :message="$t('agent-manager.configuration.packageSecurityTitle')"
      show-icon
      type="info"
    />
    <a-spin :spinning="packageReadinessLoading">
      <a-alert
        v-if="packageReadinessError"
        class="mb-4"
        :message="packageReadinessError"
        show-icon
        type="error"
      >
        <template #action>
          <a-button size="small" @click="loadPackageReadiness(packageForm.id)">
            {{ $t('agent-manager.common.refresh') }}
          </a-button>
        </template>
      </a-alert>
      <a-alert
        v-if="packageReadinessReasons.length"
        class="mb-4"
        :message="$t('agent-manager.configuration.readinessBlocked')"
        show-icon
        type="warning"
      >
        <template #description>
          <ul class="m-0 ps-5">
            <li v-for="reason in packageReadinessReasons" :key="reason.key">
              {{ reason.text }}
            </li>
          </ul>
        </template>
      </a-alert>
      <a-form layout="vertical" :model="packageForm">
        <a-form-item :label="$t('agent-manager.common.environment')">
          <a-input
            :value="`${packageConfiguration?.environmentName ?? ''} (${packageConfiguration?.environmentCode ?? ''})`"
            disabled
          />
        </a-form-item>
        <a-form-item :label="$t('agent-manager.configuration.target')">
          <a-radio-group
            v-model:value="selectedPackageTargetKey"
            :disabled="Boolean(downloadedPackageMetadata)"
          >
            <a-radio-button
              v-for="target in availablePackageTargets"
              :key="`${target.os}/${target.arch}`"
              :value="`${target.os}/${target.arch}`"
            >
              {{ packageTargetLabel(target) }}
            </a-radio-button>
          </a-radio-group>
          <a-empty
            v-if="!packageReadinessLoading && !availablePackageTargets.length"
            :description="$t('agent-manager.configuration.noAvailableTarget')"
          />
        </a-form-item>
        <a-form-item :label="$t('agent-manager.configuration.activation')">
          <a-radio-group
            v-model:value="packageForm.activation"
            :disabled="Boolean(downloadedPackageMetadata)"
          >
            <a-radio value="pending">
              {{ $t('agent-manager.configuration.activationPending') }}
            </a-radio>
            <a-radio value="ticket">
              {{ $t('agent-manager.configuration.activationTicket') }}
            </a-radio>
          </a-radio-group>
        </a-form-item>
        <a-form-item
          v-if="packageForm.activation === 'ticket'"
          :label="$t('agent-manager.configuration.enrollmentTicketValidity')"
        >
          <a-input-number
            v-model:value="packageForm.validityMinutes"
            :disabled="Boolean(downloadedPackageMetadata)"
            :max="43200"
            :min="1"
          />
        </a-form-item>
        <a-alert
          class="mb-4"
          :message="
            packageForm.activation === 'ticket'
              ? $t('agent-manager.configuration.activationTicketHint')
              : $t('agent-manager.configuration.activationPendingHint')
          "
          show-icon
          type="warning"
        />
        <a-descriptions v-if="selectedPackageTarget" :column="1" bordered size="small">
          <a-descriptions-item :label="$t('agent-manager.configuration.fileName')">
            {{
              downloadedPackageMetadata?.fileName ||
              selectedPackageTarget?.fileName ||
              selectedPackageFileName
            }}
          </a-descriptions-item>
          <a-descriptions-item :label="$t('agent-manager.configuration.version')">
            {{
              downloadedPackageMetadata?.version ||
              selectedPackageTarget?.version ||
              packageReadiness?.version ||
              '-'
            }}
          </a-descriptions-item>
          <a-descriptions-item :label="$t('agent-manager.configuration.sha256')">
            <a-typography-text v-if="downloadedPackageMetadata?.sha256" code copyable>
              {{ downloadedPackageMetadata.sha256 }}
            </a-typography-text>
            <span v-else-if="downloadedPackageMetadata">
              {{ $t('agent-manager.configuration.sha256Unavailable') }}
            </span>
            <span v-else>{{ $t('agent-manager.configuration.sha256AfterDownload') }}</span>
          </a-descriptions-item>
          <a-descriptions-item :label="$t('agent-manager.configuration.templateSha256')">
            <a-typography-text v-if="selectedPackageTarget?.templateSha256" code copyable>
              {{ selectedPackageTarget.templateSha256 }}
            </a-typography-text>
            <span v-else>-</span>
          </a-descriptions-item>
        </a-descriptions>
        <a-alert
          v-if="downloadedPackageMetadata"
          class="mt-4"
          :message="$t('agent-manager.configuration.downloadCompleteHint')"
          show-icon
          type="success"
        />
        <a-alert
          v-if="selectedPackageTarget"
          class="mt-4"
          :description="
            packageForm.os === 'windows'
              ? $t('agent-manager.configuration.installWindows', {
                  fileName:
                    downloadedPackageMetadata?.fileName ||
                    selectedPackageTarget.fileName ||
                    selectedPackageFileName,
                })
              : $t('agent-manager.configuration.installLinuxDarwin', {
                  fileName:
                    downloadedPackageMetadata?.fileName ||
                    selectedPackageTarget.fileName ||
                    selectedPackageFileName,
                })
          "
          :message="$t('agent-manager.configuration.installTitle')"
          show-icon
          type="info"
        />
      </a-form>
    </a-spin>
  </a-modal>
</template>
