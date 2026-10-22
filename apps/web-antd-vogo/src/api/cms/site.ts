import { requestClient } from '#/api/request';

export namespace CmsSiteApi {
  export type SiteTemplate = 'clean' | 'gradient' | 'midnight';

  export interface Seo {
    seoDescription: string;
    seoKeywords: string;
    seoTitle: string;
  }

  export interface Section {
    code: string;
    configured: boolean;
    content: string;
    extra: Record<string, unknown>;
    image: string;
    linkUrl: string;
    status: number;
    subtitle: string;
    title: string;
    visible: boolean;
  }

  export interface SiteSettings {
    brandColor: string;
    sections: Section[];
    seo: Seo;
    template: SiteTemplate;
  }

  export interface AppearanceParams {
    brandColor: string;
    template: SiteTemplate;
  }

  export type SeoParams = Seo;

  export type SectionParams = Omit<Section, 'configured' | 'visible'>;
}

export async function getCmsSiteApi() {
  return requestClient.get<CmsSiteApi.SiteSettings>('/admin/cms/site');
}

export async function saveCmsSiteAppearanceApi(data: CmsSiteApi.AppearanceParams) {
  return requestClient.post('/admin/cms/site/appearance', data);
}

export async function saveCmsSiteSeoApi(data: CmsSiteApi.SeoParams) {
  return requestClient.post('/admin/cms/site/seo', data);
}

export async function saveCmsSiteSectionApi(data: CmsSiteApi.SectionParams) {
  return requestClient.post('/admin/cms/site/section', data);
}
