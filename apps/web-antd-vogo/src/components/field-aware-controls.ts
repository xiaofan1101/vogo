import type { App } from 'vue';

import { defineComponent, h } from 'vue';

import { ConfigProvider, FormItem } from 'ant-design-vue';

import { antdDirection } from '#/adapter/antd-config';
import { useFieldAccess } from '#/composables/use-field-access';

// Preserve Ant Design's public props/slots; field restrictions are consumed at
// rendering time instead of manipulating DOM nodes or changing global theme CSS.
// 表格的隐藏列由 components/resizable-table 处理（它同时负责拖动列宽）。
const FieldFormItem = defineComponent({
  name: 'FieldAwareFormItem',
  inheritAttrs: false,
  setup(_, { attrs, slots }) {
    const access = useFieldAccess();
    return () => {
      const key = attrs['data-field'] ?? attrs.name;
      const resource = attrs['data-field-resource'] as string | undefined;
      if (key && !access.canView(key, resource)) return null;
      const readonly =
        !!key && attrs['data-field-query'] === undefined && !access.canEdit(key, resource);
      return h(FormItem, attrs, {
        ...slots,
        default: () =>
          readonly
            ? h(
                ConfigProvider,
                { componentDisabled: true, direction: antdDirection.value },
                { default: () => slots.default?.() },
              )
            : slots.default?.(),
      });
    };
  },
});
export function registerFieldAwareControls(app: App) {
  app.component('AFormItem', FieldFormItem);
}
