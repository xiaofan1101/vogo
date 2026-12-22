---
outline: deep
---

# Current Form API

Forms use Zod 4, TanStack Form, and Vben's `FormContextApi`. Declare business types with `useVbenForm<TFormValues, TSubmitValues>` in the application adapter. Only the current contract is supported.

## Values and submission

- `getRawValues()` returns an independent raw snapshot.
- `getValues()` returns the result of `codec.encode`; without a codec it returns an independent copy of the raw values.
- `getValueSnapshot()` returns `{ rawValues, values }` from the same read.
- `setValues()` fills component values. `setSubmitValues()` decodes a complete submission object using `codec.decode`.
- `handleSubmit(values, rawValues)` receives both representations.
- `handleValuesChange(rawValues, fieldsChanged, getFormattedValues)` encodes lazily through its third argument.

The codec's encode and decode functions are synchronous. Split date ranges, join arrays, and rename fields in one codec. Use synchronous schema `parse` inside encode when a schema transform is required.

## Actions and validation

Use `reset`, `submit`, `validateAndSubmit`, and `clearValidation`. After mount, `formApi.form` exposes `FormContextApi`. Register rules with `setupVbenForm({ rules })`. Field rules accept registered names or Zod schemas. `formFieldProps.validateOn` selects blur/change events; submission always validates. `asyncDebounceMs` controls async field validation. Clearing validation invalidates pending results.

## Dependencies and arrays

Use `dependencies: { triggerFields, resolve(context) }`. The context contains readonly values, actions, controller, and row-aware schema information. Resolution updates one complete dynamic state; stale async results are discarded. Omit rules to retain static validation, or return `rules: null` to disable it.

Array fields use `type: 'array'`, `children`, and `arrayProps`. Bind custom field controls through slot `componentProps`. Use `useFieldValue`, `useFieldValues`, and `useFieldError` for focused subscriptions, `useSelector` for combined public state, and `useValues` when all values are required.

## Component adapters

Adapters declare model properties and events. Enable `changeEventFallback` only for components that actually emit change without model-update events. This supports current component integration, not retired form APIs.

See [Form component](/en/components/common-ui/vben-form).
