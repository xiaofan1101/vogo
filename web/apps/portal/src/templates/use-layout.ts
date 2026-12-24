import type { MemberMenuItem } from '../api';

import { computed, ref } from 'vue';

import { copy } from '../copy';
import { useMember } from '../member/use-member';
import { siteLogo } from '../site/brand';
import { footerView, navItems } from '../site/content';
import { useSite } from '../site/use-site';

/** 三套模板布局共用的页头、导航与页脚数据。 */
export function useLayout() {
  const site = useSite();
  const member = useMember();
  const menuOpen = ref(false);
  const siteName = computed(() => site.siteName());
  return {
    brandColor: computed(() => site.state.brandColor),
    footer: computed(() =>
      footerView(
        site.state.sections.footer,
        {
          copyrightOwner: site.state.site?.copyrightOwner ?? '',
          icp: site.state.site?.icp ?? '',
          serviceEmail: site.state.site?.serviceEmail ?? '',
          servicePhone: site.state.site?.servicePhone ?? '',
          siteName: siteName.value,
        },
        new Date().getFullYear(),
      ),
    ),
    initial: computed(() => siteName.value.slice(0, 1)),
    logo: computed(() => siteLogo(site.state.site)),
    memberAvatar: computed(() => member.state.profile?.avatarUrl ?? ''),
    memberLabel: computed(
      () => member.state.profile?.nickname || member.state.profile?.username || copy.login,
    ),
    menuOpen,
    nav: computed(() =>
      navItems({
        adminEntry: Boolean(site.state.site?.adminEntryEnabled),
        developerPortal: Boolean(site.state.site?.developerPortal),
        hasArticles: site.state.articles.length > 0,
        hasDocs: site.state.hasDocs,
        memberMenus: member.state.menus as MemberMenuItem[],
        sections: site.state.sections,
      }),
    ),
    siteName,
  };
}
