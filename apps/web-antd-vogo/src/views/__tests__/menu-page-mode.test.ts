import { describe, expect, it } from 'vitest';

import { isWebAddress, menuEditPayload, menuPageMode } from '../system/menu/menu-page-mode';
import { MENU_TYPE } from '../system/menu/menu-type';

const form = {
  component: '/system/user/index',
  iframeSrc: 'https://grafana.example.com',
  keepAlive: true,
  link: 'https://example.com/docs',
  name: 'Docs',
  title: '文档',
  type: MENU_TYPE.menu,
};

describe('menu page mode', () => {
  it('reads how an existing menu opens', () => {
    expect(menuPageMode({ iframeSrc: '', link: 'https://example.com' })).toBe('link');
    expect(menuPageMode({ iframeSrc: 'https://example.com', link: '' })).toBe('iframe');
    expect(menuPageMode({ iframeSrc: '', link: '' })).toBe('page');
    expect(menuPageMode()).toBe('page');
  });

  it('sends only the address the chosen mode uses', () => {
    expect(menuEditPayload(form, 'link')).toMatchObject({
      component: '',
      iframeSrc: '',
      keepAlive: false,
      link: 'https://example.com/docs',
    });
    expect(menuEditPayload(form, 'iframe')).toMatchObject({
      component: '',
      iframeSrc: 'https://grafana.example.com',
      link: '',
    });
    expect(menuEditPayload(form, 'page')).toMatchObject({
      component: '/system/user/index',
      iframeSrc: '',
      keepAlive: true,
      link: '',
    });
    expect(menuEditPayload({ ...form, type: MENU_TYPE.directory }, 'link')).toMatchObject({
      iframeSrc: '',
      keepAlive: false,
      link: '',
    });
  });

  it('accepts only http and https addresses', () => {
    expect(isWebAddress('https://example.com/a')).toBe(true);
    expect(isWebAddress(' http://grafana.internal ')).toBe(true);
    expect(isWebAddress('javascript:alert(1)')).toBe(false);
    expect(isWebAddress('example.com')).toBe(false);
  });
});
