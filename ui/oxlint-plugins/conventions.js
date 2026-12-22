import path from "node:path";

const OWN_MODULE_DIRS = [
  "stores",
  "hooks",
  "utils",
  "api",
  "client",
  "components",
  "pages",
];
const OWN_MODULE_ALIAS = new RegExp(`^@/(${OWN_MODULE_DIRS.join("|")})(/|$)`);
const MOCK_METHODS = new Set(["mock", "doMock"]);

const SDK_HELPER = /(Options|Mutation|QueryKey)$/;
const TAILWIND_HEX = /-\[#[0-9A-Fa-f]{3,8}\]/;
const HEX_COLOR =
  /#(?:[0-9A-Fa-f]{3,4}|[0-9A-Fa-f]{6}|[0-9A-Fa-f]{8})(?![0-9A-Za-z])/;
const VIEWPORT_CALC = /calc\(\s*100[dsl]?vh(?![0-9A-Za-z])/;

function stringParts(node) {
  if (node.type === "Literal" && typeof node.value === "string") {
    return [node.value];
  }
  if (node.type === "TemplateLiteral") {
    return node.quasis.map((quasi) => quasi.value.cooked ?? quasi.value.raw);
  }
  return [];
}

function reportStrings(context, pattern, messageId) {
  const check = (node) => {
    if (node.parent?.type === "ImportDeclaration") return;
    if (node.parent?.type === "TSLiteralType") return;
    if (stringParts(node).some((part) => pattern.test(part))) {
      context.report({ node, messageId });
    }
  };
  return { Literal: check, TemplateLiteral: check };
}

function isFilterBooleanJoin(node) {
  const callee = node.callee;
  if (callee.type !== "MemberExpression" || callee.property.name !== "join") {
    return false;
  }
  const filterCall = callee.object;
  return (
    filterCall.type === "CallExpression" &&
    filterCall.callee.type === "MemberExpression" &&
    filterCall.callee.property.name === "filter" &&
    filterCall.arguments.length === 1 &&
    filterCall.arguments[0].type === "Identifier" &&
    filterCall.arguments[0].name === "Boolean"
  );
}

function isConditional(node) {
  return (
    node.type === "ConditionalExpression" ||
    (node.type === "LogicalExpression" && node.operator !== "??")
  );
}

function srcRoot(filename) {
  const marker = `${path.sep}src${path.sep}`;
  const index = filename.lastIndexOf(marker);
  return index === -1 ? null : filename.slice(0, index + marker.length - 1);
}

function isOwnModule(specifier, filename) {
  if (OWN_MODULE_ALIAS.test(specifier)) return true;
  if (!specifier.startsWith(".")) return false;
  const root = srcRoot(filename);
  if (!root) return false;
  const [top] = path
    .relative(root, path.resolve(path.dirname(filename), specifier))
    .split(path.sep);
  return OWN_MODULE_DIRS.includes(top);
}

function hasThrowOnError(argument) {
  return argument.properties.some(
    (property) =>
      property.type === "Property" &&
      !property.computed &&
      (property.key.name ?? property.key.value) === "throwOnError",
  );
}

function isFunction(node) {
  return (
    node?.type === "ArrowFunctionExpression" ||
    node?.type === "FunctionExpression"
  );
}

function onlyCall(fn) {
  if (fn.body.type === "CallExpression") return fn.body;
  if (fn.body.type !== "BlockStatement" || fn.body.body.length !== 1) {
    return null;
  }
  const [statement] = fn.body.body;
  const expression =
    statement.type === "ExpressionStatement"
      ? statement.expression
      : statement.type === "ReturnStatement"
        ? statement.argument
        : null;
  return expression?.type === "CallExpression" ? expression : null;
}

function isSetTimeout(callee) {
  const name =
    callee.type === "MemberExpression" ? callee.property.name : callee.name;
  return name === "setTimeout";
}

function isCallTo(node, name) {
  return node?.callee.type === "Identifier" && node.callee.name === name;
}

function isFixedWait(executor) {
  if (!isFunction(executor)) return false;
  const [resolve] = executor.params;
  const timer = onlyCall(executor);
  if (resolve?.type !== "Identifier" || !timer || !isSetTimeout(timer.callee)) {
    return false;
  }
  const [callback] = timer.arguments;
  return (
    (callback?.type === "Identifier" && callback.name === resolve.name) ||
    (isFunction(callback) && isCallTo(onlyCall(callback), resolve.name))
  );
}

export default {
  meta: { name: "conventions" },
  rules: {
    "use-cn": {
      meta: {
        type: "suggestion",
        messages: {
          template:
            "Build a conditional className with cn() from @shellhub/design-system, not a template literal.",
          join: "Build a conditional className with cn() from @shellhub/design-system, not .filter(Boolean).join().",
        },
      },
      create(context) {
        return {
          JSXAttribute(node) {
            if (node.name.name !== "className") return;
            const expression =
              node.value?.type === "JSXExpressionContainer"
                ? node.value.expression
                : null;
            if (
              expression?.type === "TemplateLiteral" &&
              expression.expressions.some(isConditional)
            ) {
              context.report({ node: expression, messageId: "template" });
            }
            if (
              expression?.type === "CallExpression" &&
              isFilterBooleanJoin(expression)
            ) {
              context.report({ node: expression, messageId: "join" });
            }
          },
        };
      },
    },
    "sdk-throw-on-error": {
      meta: {
        type: "problem",
        messages: {
          missing:
            "Call the generated SDK with throwOnError: true, and narrow the error with isSdkError. Write throwOnError: false where the caller reads { data, error } itself.",
          inline:
            "Pass the SDK call an object literal that names throwOnError; the rule cannot see the option inside a variable.",
        },
      },
      create(context) {
        const sdkFunctions = new Set();
        return {
          ImportDeclaration(node) {
            if (
              node.source.value !== "@/client" ||
              node.importKind === "type"
            ) {
              return;
            }
            for (const specifier of node.specifiers) {
              if (
                specifier.type === "ImportSpecifier" &&
                specifier.importKind !== "type" &&
                /^[a-z]/.test(specifier.imported.name) &&
                !SDK_HELPER.test(specifier.imported.name)
              ) {
                sdkFunctions.add(specifier.local.name);
              }
            }
          },
          CallExpression(node) {
            if (
              node.callee.type !== "Identifier" ||
              !sdkFunctions.has(node.callee.name)
            ) {
              return;
            }
            const [argument] = node.arguments;
            if (argument && argument.type !== "ObjectExpression") {
              context.report({ node, messageId: "inline" });
            } else if (!argument || !hasThrowOnError(argument)) {
              context.report({ node, messageId: "missing" });
            }
          },
        };
      },
    },
    "no-own-module-mock": {
      meta: {
        type: "problem",
        messages: {
          mock: "Run the console's own components, pages, stores, hooks, utils and API client for real, and fake the network with MSW. Mock one only where jsdom cannot run it, or where the test needs a failure, timing or cost the real module cannot give, and give the reason in the suppression.",
        },
      },
      create(context) {
        return {
          CallExpression(node) {
            const { callee } = node;
            if (
              callee.type !== "MemberExpression" ||
              callee.object.type !== "Identifier" ||
              callee.object.name !== "vi" ||
              !MOCK_METHODS.has(callee.property.name)
            ) {
              return;
            }
            const [specifier] = node.arguments;
            if (
              specifier?.type === "Literal" &&
              typeof specifier.value === "string" &&
              isOwnModule(specifier.value, context.filename)
            ) {
              context.report({ node: specifier, messageId: "mock" });
            }
          },
        };
      },
    },
    "no-fixed-wait": {
      meta: {
        type: "problem",
        messages: {
          wait: "Wait for what the test expects, with findBy or waitFor, or drive the clock with fake timers. A fixed wait is slow, and too short on a busy runner.",
        },
      },
      create(context) {
        return {
          NewExpression(node) {
            if (
              node.callee.type === "Identifier" &&
              node.callee.name === "Promise" &&
              isFixedWait(node.arguments[0])
            ) {
              context.report({ node, messageId: "wait" });
            }
          },
        };
      },
    },
    "no-hex-color": {
      meta: {
        type: "suggestion",
        messages: {
          hex: "Style with a semantic token (bg-surface, text-text-primary, …) so the colour follows the theme, not a hex value.",
        },
      },
      create(context) {
        const tailwind = reportStrings(context, TAILWIND_HEX, "hex");
        return {
          ...tailwind,
          JSXAttribute(node) {
            if (node.name.name !== "style" || !node.value) return;
            if (HEX_COLOR.test(context.sourceCode.getText(node.value))) {
              context.report({ node, messageId: "hex" });
            }
          },
        };
      },
    },
    "no-viewport-calc": {
      meta: {
        type: "suggestion",
        messages: {
          calc: "Fill <main> with h-full or min-h-full; calc(100vh - …) breaks under the block-<main> layout.",
        },
      },
      create(context) {
        return reportStrings(context, VIEWPORT_CALC, "calc");
      },
    },
  },
};
