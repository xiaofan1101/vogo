import { flushPromises, mount } from '@vue/test-utils';

import { describe, expect, it, vi } from 'vitest';

import { QrCodeImage } from '..';

const encoded: string[] = [];

vi.mock('@vueuse/integrations/useQRCode', async () => {
  const { computed, toValue } = await import('vue');
  return {
    useQRCode: (text: () => string) =>
      computed(() => {
        const value = toValue(text);
        encoded.push(value);
        return value ? `data:image/png;base64,${btoa(value)}` : '';
      }),
  };
});

describe('qrcode-image.vue', () => {
  it('renders the QR code for the given value locally', async () => {
    const wrapper = mount(QrCodeImage, {
      props: {
        alt: 'authenticator',
        size: 120,
        value: 'otpauth://totp/Vogo:admin?secret=ABC',
      },
    });
    await flushPromises();

    const image = wrapper.get('[data-testid="qrcode-image"]');
    expect(image.attributes('src')).toMatch(/^data:image\/png;base64,/);
    expect(image.attributes('width')).toBe('120');
    expect(image.attributes('alt')).toBe('authenticator');
    expect(encoded).toContain('otpauth://totp/Vogo:admin?secret=ABC');
  });

  it('follows value changes', async () => {
    const wrapper = mount(QrCodeImage, { props: { value: 'first' } });
    await wrapper.setProps({ value: 'second' });
    await flushPromises();

    expect(wrapper.get('img').attributes('src')).toBe(
      `data:image/png;base64,${btoa('second')}`,
    );
  });
});
