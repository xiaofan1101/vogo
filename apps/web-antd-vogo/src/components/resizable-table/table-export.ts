import type { InjectionKey, Ref } from 'vue';

import { computed, inject, provide, shallowRef } from 'vue';

/** 一张可以导出的表格：页面框架的「导出」按钮按它导出。 */
export interface ExportableTable {
  /** 表格的根元素，用来判断表格当前是否显示（例如不在隐藏的标签页里） */
  element: () => HTMLElement | undefined;
  /** 有分页且有数据时可以导出 */
  exportable: Ref<boolean>;
  /** 导出：没有勾选时导出当前页，勾选了只导出勾选的行 */
  run: () => Promise<void>;
}

export interface TableExportRegistry {
  /** 有表格可以导出时为 true，页面框架据此显示「导出」按钮 */
  available: Ref<boolean>;
  register: (table: ExportableTable) => () => void;
  /** 导出页面上正在显示的第一张可导出的表格；没有时返回 false */
  run: () => Promise<boolean>;
}

const TABLE_EXPORT_KEY: InjectionKey<TableExportRegistry> = Symbol('table-export');

function isDisplayed(element: HTMLElement | undefined): boolean {
  if (!element?.isConnected) return false;
  return element.checkVisibility?.() ?? true;
}

/**
 * 页面框架（BusinessDataView）提供的导出登记：页面里的表格挂载时登记，页面框架在工具栏放一个「导出」按钮，
 * 点击时导出正在显示的那张表格（多个标签页各有表格时，导出当前标签页的）。
 */
export function provideTableExport(): TableExportRegistry {
  const tables = shallowRef<ExportableTable[]>([]);
  const registry: TableExportRegistry = {
    available: computed(() => tables.value.some((table) => table.exportable.value)),
    register(table) {
      tables.value = [...tables.value, table];
      return () => {
        tables.value = tables.value.filter((item) => item !== table);
      };
    },
    async run() {
      const target = tables.value.find(
        (table) => table.exportable.value && isDisplayed(table.element()),
      );
      if (!target) return false;
      await target.run();
      return true;
    },
  };
  provide(TABLE_EXPORT_KEY, registry);
  return registry;
}

/** 表格取所在页面框架的导出登记；不在页面框架里时为 undefined，表格自己显示导出按钮。 */
export function injectTableExport(): TableExportRegistry | undefined {
  return inject(TABLE_EXPORT_KEY, undefined);
}
