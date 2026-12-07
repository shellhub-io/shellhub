import type { ElementType } from "react";

type ButtonInteraction = {
  Component: ElementType;
  props: Record<string, unknown>;
  loadingClass: string | undefined;
};

/**
 * buttonInteraction resolves the element a Button or IconButton renders and the props to spread
 * on it. For a native button, props default type to button unless the caller set one, and set
 * disabled and aria-busy; for any other element they set aria-disabled, and loadingClass is
 * pointer-events-none while loading, because the DOM does not disable it. The caller's disabled
 * never reaches props as given: it becomes disabled on a native button and aria-disabled on any
 * other element. The caller's type is kept on a native button and dropped on any other element.
 * A caller's aria-busy or aria-disabled overrides the default.
 */
export function buttonInteraction(
  as: ElementType | undefined,
  loading: boolean,
  rest: object,
): ButtonInteraction {
  const Component: ElementType = as ?? "button";
  const isNativeButton = !as || as === "button";

  const {
    type: callerType,
    disabled: callerDisabled,
    ...forwardedRest
  } = rest as Record<string, unknown> & { type?: unknown; disabled?: unknown };

  const isDisabled = loading || Boolean(callerDisabled);

  const interactionProps = isNativeButton
    ? {
        type: (callerType as string | undefined) ?? "button",
        disabled: isDisabled || undefined,
        "aria-busy": loading ? ("true" as const) : undefined,
      }
    : {
        "aria-disabled": isDisabled ? ("true" as const) : undefined,
      };

  const loadingClass =
    !isNativeButton && loading ? "pointer-events-none" : undefined;

  return {
    Component,
    props: { ...interactionProps, ...forwardedRest },
    loadingClass,
  };
}
