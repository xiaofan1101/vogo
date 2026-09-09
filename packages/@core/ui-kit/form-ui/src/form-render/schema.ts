import type {
  BaseFormComponentType,
  FormCommonConfig,
  FormDependenciesResolveContext,
  FormFieldProps,
  FormItemDependencies,
  FormSchema,
  FormSchemaContext,
  MaybeComponentProps,
} from '../types';

import { get, isFunction, mergeWithArrayOverride } from '@vben-core/shared/utils';

import { resolveChildUpdateFieldName } from '../field-name';

type AnyFormSchema = FormSchema<BaseFormComponentType, Record<string, any>>;

export type NormalizedFormFieldSchema = FormFieldProps & {
  commonComponentProps: MaybeComponentProps;
  formFieldProps: Record<string, any>;
  formItemClass: string;
};

interface CreateFormFieldSchemaOptions {
  commonConfig?: FormCommonConfig;
  disabled?: boolean;
  forceHideLabel?: boolean;
  globalCommonConfig?: FormCommonConfig;
  hidden?: boolean;
}

interface CreateArrayChildSchemaOptions extends CreateFormFieldSchemaOptions {
  arrayField: string;
  index: number;
}

function createSchemaContext(
  baseContext: FormSchemaContext,
  values?: Partial<Record<string, any>>,
): FormSchemaContext {
  const rootValues = values as Record<string, any> | undefined;
  return {
    ...baseContext,
    rootValues,
    row: baseContext.rowPath && rootValues ? get(rootValues, baseContext.rowPath) : undefined,
  };
}

function scopeRowFieldName(rowPath: string, fieldName: string) {
  if (!fieldName) {
    return fieldName;
  }

  if (fieldName.startsWith('$root.')) {
    return fieldName.slice('$root.'.length);
  }

  if (fieldName.startsWith('$row.')) {
    return `${rowPath}.${fieldName.slice('$row.'.length)}`;
  }

  if (fieldName === rowPath || fieldName.startsWith(`${rowPath}.`)) {
    return fieldName;
  }

  return `${rowPath}.${fieldName}`;
}

function wrapComponentProps(
  componentProps: AnyFormSchema['componentProps'],
  baseContext: FormSchemaContext,
) {
  if (!isFunction(componentProps)) {
    return componentProps;
  }

  return () => componentProps(baseContext);
}

function wrapCommonConfig(
  commonConfig: FormCommonConfig | undefined,
  baseContext: FormSchemaContext,
) {
  if (!commonConfig || !isFunction(commonConfig.componentProps)) {
    return commonConfig;
  }

  return {
    ...commonConfig,
    componentProps: wrapComponentProps(commonConfig.componentProps, baseContext),
  };
}

function wrapCustomParamsRender(render: AnyFormSchema['help'], baseContext: FormSchemaContext) {
  if (!isFunction(render)) {
    return render;
  }

  return () => render(baseContext);
}

function wrapRenderComponentContent(
  render: AnyFormSchema['renderComponentContent'],
  baseContext: FormSchemaContext,
) {
  if (!isFunction(render)) {
    return render;
  }

  return () => render(baseContext);
}

function scopeDependencies(
  dependencies: FormItemDependencies | undefined,
  baseContext: FormSchemaContext,
): FormItemDependencies | undefined {
  if (!dependencies) {
    return dependencies;
  }

  const rowPath = baseContext.rowPath;
  if (!rowPath) {
    return dependencies;
  }

  const triggerFields =
    dependencies.triggerFields?.map((fieldName) => scopeRowFieldName(rowPath, fieldName)) ?? [];
  return {
    resolve(context: FormDependenciesResolveContext) {
      return dependencies.resolve({
        ...context,
        schema: createSchemaContext(baseContext, context.values as Partial<Record<string, any>>),
      });
    },
    triggerFields,
  };
}

function createArrayComponentProps(schema: AnyFormSchema, options: CreateFormFieldSchemaOptions) {
  return {
    ...('arrayProps' in schema ? schema.arrayProps : undefined),
    commonConfig: options.commonConfig,
    globalCommonConfig: options.globalCommonConfig,
    schema: getFormArraySchemaChildren(schema),
  };
}

function createArrayFieldSchema(schema: AnyFormSchema, options: CreateFormFieldSchemaOptions) {
  const restSchema = { ...(schema as AnyFormSchema & Record<string, any>) };
  Reflect.deleteProperty(restSchema, 'arrayProps');
  Reflect.deleteProperty(restSchema, 'children');
  Reflect.deleteProperty(restSchema, 'type');

  return {
    ...restSchema,
    component: 'VbenFormFieldArray',
    componentProps: createArrayComponentProps(schema, options),
  };
}

interface FormArraySchemaLike {
  children?: unknown;
  fieldName?: string;
}

interface UpdatableFormSchemaLike extends FormArraySchemaLike {
  fieldName: string;
}

function setSchemaChildren<TSchema extends UpdatableFormSchemaLike>(
  schema: TSchema,
  children: TSchema[],
) {
  if ('children' in schema && Array.isArray(schema.children)) {
    return {
      ...schema,
      children,
    } as TSchema;
  }

  return schema;
}

export function getFormArraySchemaChildren<TSchema = FormSchema>(
  schema: FormArraySchemaLike,
): TSchema[] {
  if ('children' in schema && Array.isArray(schema.children)) {
    return schema.children as TSchema[];
  }

  return [];
}

export function isFormArraySchema(schema: Partial<AnyFormSchema>) {
  return 'type' in schema && schema.type === 'array';
}

export function resolveArrayChildFieldName(rowPath: string, fieldName: string) {
  return scopeRowFieldName(rowPath, fieldName);
}

export function updateFormSchemaList<TSchema extends UpdatableFormSchemaLike>(
  currentSchema: TSchema[],
  updated: Partial<TSchema>[],
): TSchema[] {
  return currentSchema.map((schema) => {
    const exactUpdatedData = updated.find((item) => item.fieldName === schema.fieldName);
    if (exactUpdatedData) {
      return mergeWithArrayOverride(exactUpdatedData, schema) as TSchema;
    }

    const children = getFormArraySchemaChildren<TSchema>(schema);
    if (children.length === 0) {
      return schema;
    }
    const childUpdates = updated.flatMap((item) => {
      const fieldName = item.fieldName
        ? resolveChildUpdateFieldName(schema.fieldName, item.fieldName)
        : undefined;
      return fieldName ? [{ ...item, fieldName } as Partial<TSchema>] : [];
    });
    if (childUpdates.length === 0) {
      return schema;
    }
    return setSchemaChildren(schema, updateFormSchemaList(children, childUpdates));
  });
}

export function createFormFieldSchema(
  schema: AnyFormSchema,
  options: CreateFormFieldSchemaOptions = {},
): NormalizedFormFieldSchema {
  const commonConfig = mergeWithArrayOverride(
    options.commonConfig ?? {},
    options.globalCommonConfig ?? {},
  );
  const {
    changeEventFallback = false,
    colon = false,
    componentProps = {},
    controlClass = '',
    disabled,
    emptyStateValue,
    formFieldProps = {},
    formItemClass = '',
    hideLabel = false,
    hideRequiredMark = false,
    labelClass = '',
    labelWidth = 100,
    modelPropName = '',
    wrapperClass = '',
  } = commonConfig;

  const normalizedSchema = isFormArraySchema(schema)
    ? createArrayFieldSchema(schema, options)
    : schema;
  const commonComponentProps = isFunction(componentProps)
    ? componentProps({ fieldName: normalizedSchema.fieldName })
    : componentProps;

  let resolvedSchemaFormItemClass = normalizedSchema.formItemClass;
  if (isFunction(normalizedSchema.formItemClass)) {
    try {
      resolvedSchemaFormItemClass = normalizedSchema.formItemClass();
    } catch (error) {
      console.error('Error calling formItemClass function:', error);
      resolvedSchemaFormItemClass = '';
    }
  }

  return {
    changeEventFallback,
    colon,
    emptyStateValue,
    hideRequiredMark,
    labelWidth,
    modelPropName,
    wrapperClass,
    ...normalizedSchema,
    commonComponentProps,
    componentProps: normalizedSchema.componentProps,
    controlClass: [controlClass, normalizedSchema.controlClass].filter(Boolean).join(' '),
    formFieldProps: {
      ...formFieldProps,
      ...normalizedSchema.formFieldProps,
    },
    formItemClass: [
      'shrink-0',
      options.hidden ? 'hidden' : '',
      formItemClass,
      resolvedSchemaFormItemClass,
    ]
      .filter(Boolean)
      .join(' '),
    labelClass: [labelClass, normalizedSchema.labelClass].filter(Boolean).join(' '),
    disabled: options.disabled ?? normalizedSchema.disabled ?? disabled,
    hideLabel: options.forceHideLabel ?? normalizedSchema.hideLabel ?? hideLabel,
  } as NormalizedFormFieldSchema;
}

export function createArrayChildSchema(
  schema: AnyFormSchema,
  options: CreateArrayChildSchemaOptions,
): NormalizedFormFieldSchema {
  const rowPath = `${options.arrayField}[${options.index}]`;
  const fieldName = resolveArrayChildFieldName(rowPath, schema.fieldName);
  const baseContext: FormSchemaContext = {
    arrayField: options.arrayField,
    fieldName,
    originalFieldName: schema.fieldName,
    rowIndex: options.index,
    rowPath,
  };

  return createFormFieldSchema(
    {
      ...schema,
      componentProps: wrapComponentProps(schema.componentProps, baseContext),
      dependencies: scopeDependencies(schema.dependencies, baseContext),
      fieldName,
      help: wrapCustomParamsRender(schema.help, baseContext),
      renderComponentContent: wrapRenderComponentContent(
        schema.renderComponentContent,
        baseContext,
      ),
    },
    {
      commonConfig: wrapCommonConfig(options.commonConfig, baseContext),
      disabled: options.disabled || schema.disabled,
      forceHideLabel: true,
      globalCommonConfig: wrapCommonConfig(options.globalCommonConfig, baseContext),
    },
  );
}
