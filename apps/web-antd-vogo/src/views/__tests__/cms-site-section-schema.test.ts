import { describe, expect, it } from 'vitest';

import {
  addPlan,
  alignPricingRows,
  emptyExtra,
  fromDraft,
  removePlan,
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

  it('removes the comparison column together with its plan', () => {
    const draft = toDraft(
      section('pricing', {
        configured: true,
        extra: {
          plans: [{ name: '标准版' }, { name: '专业版' }, { name: '企业版' }],
          rows: [{ label: '支持', values: ['社区', '工单', '专属'] }],
        },
      }),
    );
    const next = removePlan(draft, 0);
    expect(next.plans.map((plan) => plan.name)).toEqual(['专业版', '企业版']);
    expect(next.rows[0]!.values).toEqual(['工单', '专属']);
    expect(draft.rows[0]!.values).toEqual(['社区', '工单', '专属']);
  });

  it('adds an unsupported value for a new plan in every row', () => {
    const draft = toDraft(
      section('pricing', {
        configured: true,
        extra: { plans: [{ name: 'A' }], rows: [{ label: '会员', values: ['yes'] }] },
      }),
    );
    const next = addPlan(draft);
    expect(next.plans).toHaveLength(2);
    expect(next.rows[0]!.values).toEqual(['yes', 'no']);
  });

  it('treats blank comparison cells as unsupported', () => {
    const aligned = alignPricingRows({
      plans: [{ name: 'A' }, { name: 'B' }],
      rows: [{ label: '会员', values: ['', '  '] }],
    });
    expect(aligned.rows[0]!.values).toEqual(['no', 'no']);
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
