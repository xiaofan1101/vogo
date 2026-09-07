import { type App, defineComponent, h } from 'vue';

import { ConfigProvider, FormItem, Table } from 'ant-design-vue';

import { useFieldAccess } from '#/composables/use-field-access';

// Preserve Ant Design's public props/slots; field restrictions are consumed at
// rendering time instead of manipulating DOM nodes or changing global theme CSS.
const FieldTable = defineComponent({
  name: 'FieldAwareTable',
  inheritAttrs: false,
  setup(_, { attrs, slots }) {
    const inherited = useFieldAccess();
    const access = useFieldAccess(() =>
      String(attrs['data-field-resource'] ?? inherited.resource.value),
    );
    return () => {
      const columns = attrs.columns as Array<Record<string, unknown>> | undefined;
      const visible = columns?.filter((column) =>
        access.canView(
          column.dataIndex ?? column.key,
          attrs['data-field-resource'] as string | undefined,
        ),
      );
      return h(Table, { ...attrs, columns: visible }, slots);
    };
  },
});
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
            ? h(ConfigProvider, { componentDisabled: true }, { default: () => slots.default?.() })
            : slots.default?.(),
      });
    };
  },
});
export function registerFieldAwareControls(app: App) {
  app.component('ATable', FieldTable);
  app.component('AFormItem', FieldFormItem);
}
