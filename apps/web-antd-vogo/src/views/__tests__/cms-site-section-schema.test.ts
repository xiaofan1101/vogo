import { describe, expect, it } from 'vitest';

import {
  alignPricingRows,
  emptyExtra,
  fromDraft,
  sectionState,
  SITE_SECTION_CODES,
  toDraft,
} from '../cms/site/section-schema';

function section(code: string, overrides: Record<string, unknown> = {}) {
  return {
    code,
    configured: false,
    content: '',
    extra: {},
    image: '',
    linkUrl: '',
    status: 1,
    subtitle: '',
    title: '',
    visible: false,
    ...overrides,
  };
}

describe('site section schema', () => {
  it('keeps the server section order', () => {
    expect(SITE_SECTION_CODES).toEqual([
      'announcement',
      'hero',
      'features',
      'showcase',
      'pricing',
      'cases',
      'cta',
      'footer',
    ]);
  });

  it('derives the admin state of each section', () => {
    expect(sectionState(section('hero'))).toBe('fallback');
    expect(sectionState(section('footer'))).toBe('fallback');
    expect(sectionState(section('features'))).toBe('empty');
    expect(sectionState(section('features', { configured: true, status: 2 }))).toBe('disabled');
    expect(sectionState(section('features', { configured: true, visible: true }))).toBe('visible');
    expect(sectionState(section('cta', { configured: true, visible: false }))).toBe('empty');
  });

  it('creates empty structured content per section', () => {
    expect(emptyExtra('pricing')).toEqual({ plans: [], rows: [] });
    expect(emptyExtra('features')).toEqual({ items: [] });
    expect(emptyExtra('announcement')).toEqual({});
  });

  it('round-trips structured content through the editor draft', () => {
    const extra = {
      items: [{ description: '隔离', icon: 'layers', points: ['开通', '续费'], title: '租户' }],
    };
    const draft = toDraft(section('features', { configured: true, extra, title: '能力' }));
    expect(draft.features[0]!.points).toBe('开通\n续费');
    const params = fromDraft('features', draft);
    expect(params.title).toBe('能力');
    expect(params.extra).toEqual(extra);
  });

  it('parses footer link lines and drops blank entries', () => {
    const draft = toDraft(section('footer'));
    draft.columns = [{ links: '文档|/docs\n\n首页 | / ', title: '产品' }];
    expect(fromDraft('footer', draft).extra).toEqual({
      columns: [
        {
          links: [
            { text: '文档', url: '/docs' },
            { text: '首页', url: '/' },
          ],
          title: '产品',
        },
      ],
      icp: '',
    });
  });

  it('aligns comparison values with the plan count without mutating input', () => {
    const extra = {
      plans: [{ name: 'A' }, { name: 'B' }],
      rows: [
        { label: '会员', values: ['yes'] },
        { label: '官网', values: ['yes', 'no', 'yes'] },
      ],
    };
    const aligned = alignPricingRows(extra);
    expect(aligned.rows).toEqual([
      { label: '会员', values: ['yes', 'no'] },
      { label: '官网', values: ['yes', 'no'] },
    ]);
    expect(extra.rows[0]!.values).toEqual(['yes']);
  });
});
