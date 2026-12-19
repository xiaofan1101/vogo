import type { AgentManagerApi } from '#/api/agent-manager';

import { createApp, h, nextTick, reactive } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import PackageDialog from '../components/package-dialog.vue';

const api = vi.hoisted(() => ({ download: vi.fn(), readiness: vi.fn(), save: vi.fn() }));
vi.mock('#/api/agent-manager', () => ({
  getAgentPackageReadinessApi: api.readiness,
  downloadAgentPackageApi: api.download,
}));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key}:${JSON.stringify(params)}` : key,
}));
vi.mock('@vben/utils', () => ({ downloadFileFromBlob: api.save }));

const LINUX_FILE = 'vogo-agent-task-production-linux-amd64';
const WINDOWS_FILE = 'vogo-agent-task-production-windows-amd64.exe';
const TEMPLATE_SHA256 = 'a'.repeat(64);
const DELIVERED_SHA256 = 'c'.repeat(64);

const configuration = {
  id: '11',
  environmentName: 'Production',
  environmentCode: 'production',
} as AgentManagerApi.AgentConfiguration;

function readyReadiness(): AgentManagerApi.ConfigurationPackageReadiness {
  return {
    ready: true,
    reasons: [],
    version: 'v1.4.0',
    targets: [
      { arch: 'arm64', available: false, os: 'darwin', reason: 'template_missing' },
      {
        arch: 'amd64',
        available: true,
        fileName: LINUX_FILE,
        os: 'linux',
        templateSha256: TEMPLATE_SHA256,
        version: 'v1.4.2',
      },
      {
        arch: 'amd64',
        available: true,
        fileName: WINDOWS_FILE,
        os: 'windows',
        templateSha256: 'b'.repeat(64),
        version: 'v1.4.2',
      },
    ],
  };
}

const cleanup: (() => void)[] = [];
afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

async function flush() {
  for (let n = 0; n < 4; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function openDialog() {
  const host = document.createElement('div');
  document.body.append(host);
  const state = reactive({ open: false });
  const app = createApp({
    render: () =>
      h(PackageDialog, {
        open: state.open,
        record: configuration,
        'onUpdate:open': (value: boolean) => (state.open = value),
      }),
  });
  const errors: unknown[] = [];
  app.config.errorHandler = (error) => errors.push(error);
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
  state.open = true;
  await flush();
  return errors;
}

function modal() {
  return document.querySelector<HTMLElement>('[role="dialog"]')!;
}

function downloadButton() {
  return modal().querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!;
}

function targetLabels() {
  return [...modal().querySelectorAll('.ant-radio-button-wrapper')].map((label) =>
    label.textContent?.trim(),
  );
}

function description(label: string) {
  const cell = [...modal().querySelectorAll('.ant-descriptions-item-label')].find(
    (item) => item.textContent?.trim() === `agent-manager.configuration.${label}`,
  );
  return cell?.nextElementSibling?.textContent?.trim();
}

function alerts() {
  return [...modal().querySelectorAll('.ant-alert')].map((alert) => alert.textContent ?? '');
}

async function choose(value: string) {
  modal().querySelector<HTMLInputElement>(`input[type="radio"][value="${value}"]`)!.click();
  await flush();
}

async function download() {
  downloadButton().click();
  await flush();
}

describe('agent package readiness', () => {
  it('renders the missing-template reason and an empty state without enabling download', async () => {
    api.readiness.mockResolvedValue({ ready: false, reasons: ['template_missing'], targets: [] });

    const errors = await openDialog();

    expect(api.readiness).toHaveBeenCalledWith('11');
    expect(errors).toEqual([]);
    expect(modal().textContent).toContain('readinessReasons.template_missing');
    expect(modal().querySelector('.ant-empty-description')?.textContent).toContain(
      'noAvailableTarget',
    );
    expect(downloadButton().disabled).toBe(true);
  });

  it('offers only downloadable targets and says why the other targets are blocked', async () => {
    api.readiness.mockResolvedValue(readyReadiness());

    await openDialog();

    expect(targetLabels()).toEqual(['Linux / AMD64', 'Windows / AMD64']);
    expect(alerts().join('\n')).toContain(
      `agent-manager.configuration.targetReadinessReason:${JSON.stringify({
        reason: 'agent-manager.configuration.readinessReasons.template_missing',
        target: 'macOS / ARM64',
      })}`,
    );
    expect(downloadButton().disabled).toBe(false);
  });

  it('keeps download disabled until a failed readiness check is retried successfully', async () => {
    api.readiness.mockRejectedValueOnce(new Error('offline')).mockResolvedValue(readyReadiness());

    await openDialog();

    expect(alerts().join('\n')).toContain('agent-manager.configuration.readinessLoadFailed');
    expect(downloadButton().disabled).toBe(true);
    [...modal().querySelectorAll<HTMLButtonElement>('.ant-alert button')]
      .find((button) => button.textContent?.trim() === 'agent-manager.common.refresh')!
      .click();
    await flush();

    expect(api.readiness).toHaveBeenCalledTimes(2);
    expect(api.readiness).toHaveBeenLastCalledWith('11');
    expect(alerts().join('\n')).not.toContain('readinessLoadFailed');
    expect(downloadButton().disabled).toBe(false);
  });
});

describe('agent package delivery', () => {
  it('appends the one-time enrollment ticket to the single binary download and locks the dialog afterwards', async () => {
    api.readiness.mockResolvedValue(readyReadiness());
    api.download.mockResolvedValue({ data: new Blob(['agent']), headers: {} });
    await openDialog();
    expect(alerts().join('\n')).toContain('agent-manager.configuration.activationPendingHint');
    expect(modal().querySelector('.ant-input-number')).toBeNull();

    await choose('ticket');

    expect(alerts().join('\n')).toContain('agent-manager.configuration.activationTicketHint');
    expect(modal().querySelector<HTMLInputElement>('.ant-input-number input')?.value).toBe('30');
    await download();
    expect(api.download).toHaveBeenCalledTimes(1);
    expect(api.download).toHaveBeenCalledWith({
      activation: 'ticket',
      arch: 'amd64',
      id: '11',
      os: 'linux',
      validityMinutes: 30,
    });
    // 票据只随这一次下载的二进制发出：下载后不能用同一窗口再要一份。
    expect(downloadButton().disabled).toBe(true);
    expect(
      [...modal().querySelectorAll<HTMLInputElement>('input[type="radio"]')].every(
        (input) => input.disabled,
      ),
    ).toBe(true);
  });

  it('shows the template digest before download and the delivered file, version and digest after it', async () => {
    api.readiness.mockResolvedValue(readyReadiness());
    const binary = new Blob(['agent']);
    api.download.mockResolvedValue({
      data: binary,
      headers: {
        'content-disposition': `attachment; filename*=UTF-8''${LINUX_FILE}-v1.4.3`,
        'x-vogo-agent-sha256': DELIVERED_SHA256,
        'x-vogo-agent-version': 'v1.4.3',
      },
    });
    await openDialog();

    expect(description('fileName')).toBe(LINUX_FILE);
    expect(description('version')).toBe('v1.4.2');
    expect(description('sha256')).toBe('agent-manager.configuration.sha256AfterDownload');
    expect(description('templateSha256')).toBe(TEMPLATE_SHA256);
    await download();

    expect(api.save).toHaveBeenCalledWith({ fileName: `${LINUX_FILE}-v1.4.3`, source: binary });
    expect(description('fileName')).toBe(`${LINUX_FILE}-v1.4.3`);
    expect(description('version')).toBe('v1.4.3');
    expect(description('sha256')).toBe(DELIVERED_SHA256);
    expect(description('templateSha256')).toBe(TEMPLATE_SHA256);
    expect(alerts().join('\n')).toContain('agent-manager.configuration.downloadCompleteHint');
  });

  it('switches install guidance to the selected platform', async () => {
    api.readiness.mockResolvedValue(readyReadiness());
    await openDialog();

    expect(alerts().join('\n')).toContain(
      `agent-manager.configuration.installLinuxDarwin:${JSON.stringify({ fileName: LINUX_FILE })}`,
    );
    await choose('windows/amd64');

    expect(description('fileName')).toBe(WINDOWS_FILE);
    expect(alerts().join('\n')).toContain(
      `agent-manager.configuration.installWindows:${JSON.stringify({ fileName: WINDOWS_FILE })}`,
    );
    expect(alerts().join('\n')).not.toContain('installLinuxDarwin');
  });
});
