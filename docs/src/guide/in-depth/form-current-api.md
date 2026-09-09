---
outline: deep
---

# 表单当前 API

表单使用 Zod 4、TanStack Form 和 Vben 的 `FormContextApi`。业务代码通过应用 adapter 的 `useVbenForm` 声明表单，接口只维护当前契约。

## 值与提交

`useVbenForm<TFormValues, TSubmitValues>` 返回 `[Form, formApi]`。在调用时声明业务类型，不在读取方法上覆盖返回类型。

- `getRawValues()`：独立的原始值快照。
- `getValues()`：由 `codec.encode` 编码的提交值；无 codec 时返回原始值的独立副本。
- `getValueSnapshot()`：同次读取的 `{ rawValues, values }`。
- `setValues()`：填充组件使用的值；`setSubmitValues()` 通过 `codec.decode` 填充完整提交对象。
- `handleSubmit(values, rawValues)`：提交值及相应的原始快照。
- `handleValuesChange(rawValues, fieldsChanged, getFormattedValues)`：仅调用第三参时才编码。

codec 的 `encode`、`decode` 是同步函数。日期范围拆分、数组转字符串、字段改名等转换在 codec 中一次完成；需要 schema transform 时在 encode 中显式调用同步 `parse`。

## 操作与校验

使用 `reset`、`submit`、`validateAndSubmit`、`clearValidation`。`formApi.form` 在组件挂载后提供 `FormContextApi`，不暴露底层表单引擎。

`setupVbenForm({ rules })` 注册规则；字段的 `rules` 接受规则名或 Zod schema。`formFieldProps.validateOn` 配置 `blur`、`change`；提交总是验证。`asyncDebounceMs` 控制异步字段校验防抖。清空校验会使尚未完成的校验结果失效。

## 字段联动

```ts
dependencies: {
  triggerFields: ['enabled'],
  resolve({ values }) {
    return { disabled: !values.enabled, rules: values.enabled ? 'required' : null };
  },
}
```

resolve 接收只读 `values`、`actions`、`controller` 和含数组行信息的 `schema`。只根据声明的触发字段重算，异步结果过期后丢弃。省略 `rules` 保留静态规则，`rules: null` 关闭静态规则。

数组字段使用 `type: 'array'`、`children`、`arrayProps`。子字段支持行内路径、`$row`、`$root`。字段控件插槽通过 `componentProps` 绑定模型值和事件。

`useFieldValue`、`useFieldValues`、`useFieldError` 用于细粒度订阅，`useSelector` 组合选择公开状态。只在需要整份值时使用 `useValues`。

## 组件适配

组件的值属性与事件在 adapter 中声明。`changeEventFallback: true` 只用于实际仅发送 change 事件的组件；默认使用模型更新事件。它是组件事件接入能力，不是旧版表单 API。

详见 [表单组件](/components/common-ui/vben-form)。
