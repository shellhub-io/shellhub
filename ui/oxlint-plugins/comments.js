const SUPPRESSION = /^\s*eslint-(disable|enable)(-next-line|-line)?\b/;
const SUPPRESSION_REASON = /\s--\s+\S/;
const TOOL_DIRECTIVES = [
  /^\/\s*<reference\s/,
  /^\s*@(vitest|jest)-environment\s/,
  /^\s*(prettier-ignore|istanbul ignore)\b/,
  /^\s*@ts-(expect-error|ignore|nocheck)\b/,
  /^\s*Code generated .* DO NOT EDIT\.$/,
];

const DECLARATIONS = new Set([
  "FunctionDeclaration",
  "ClassDeclaration",
  "TSInterfaceDeclaration",
  "TSTypeAliasDeclaration",
  "TSEnumDeclaration",
  "VariableDeclaration",
]);

const CLASS_MEMBERS = new Set([
  "MethodDefinition",
  "PropertyDefinition",
  "AccessorProperty",
  "TSAbstractMethodDefinition",
  "TSAbstractPropertyDefinition",
]);

function exportedLocalNames(program) {
  const names = new Set();
  for (const statement of program.body) {
    if (
      statement.type === "ExportDefaultDeclaration" &&
      statement.declaration.type === "Identifier"
    ) {
      names.add(statement.declaration.name);
    }
    if (
      statement.type === "ExportNamedDeclaration" &&
      !statement.source &&
      !statement.declaration
    ) {
      for (const specifier of statement.specifiers) {
        if (specifier.local.type === "Identifier") {
          names.add(specifier.local.name);
        }
      }
    }
  }
  return names;
}

function declaredNames(declaration) {
  if (declaration.type === "VariableDeclaration") {
    return declaration.declarations
      .filter((declarator) => declarator.id.type === "Identifier")
      .map((declarator) => declarator.id.name);
  }
  return declaration.id ? [declaration.id.name] : [];
}

function isExportedDeclaration(node, exported, isAstro) {
  if (!node) return false;
  if (
    node.type === "ExportNamedDeclaration" ||
    node.type === "ExportDefaultDeclaration"
  ) {
    return true;
  }
  if (!DECLARATIONS.has(node.type)) return false;
  if (
    node.parent?.type === "ExportNamedDeclaration" ||
    node.parent?.type === "ExportDefaultDeclaration"
  ) {
    return true;
  }
  if (node.parent?.type !== "Program") return false;
  const names = declaredNames(node);
  if (
    isAstro &&
    names.includes("Props") &&
    (node.type === "TSInterfaceDeclaration" ||
      node.type === "TSTypeAliasDeclaration")
  ) {
    return true;
  }
  return names.some((name) => exported.has(name));
}

function documentedNode(sourceCode, comment) {
  const text = sourceCode.text;
  let index = comment.range[1];
  while (index < text.length && /\s/.test(text[index])) index++;
  let node = sourceCode.getNodeByRangeIndex(index);
  while (node?.parent && node.parent.range[0] === index) node = node.parent;
  return node?.range[0] === index ? node : null;
}

function isDocComment(sourceCode, comment, exported, isAstro) {
  if (comment.type !== "Block" || !comment.value.startsWith("*")) return false;
  const node = documentedNode(sourceCode, comment);
  if (!node) return false;
  if (CLASS_MEMBERS.has(node.type)) {
    const owner = node.parent?.parent;
    return isExportedDeclaration(owner, exported, isAstro);
  }
  return isExportedDeclaration(node, exported, isAstro);
}

export default {
  meta: { name: "comments" },
  rules: {
    "no-comments": {
      meta: {
        type: "suggestion",
        messages: {
          comment:
            "Write no comments. Name it in code, and put the reason in the commit message.",
          suppressionReason: "Give the suppression its reason after ' -- '.",
        },
      },
      create(context) {
        const sourceCode = context.sourceCode;
        const isAstro = context.filename.endsWith(".astro");
        return {
          Program(program) {
            const exported = exportedLocalNames(program);
            for (const comment of sourceCode.getAllComments()) {
              if (SUPPRESSION.test(comment.value)) {
                if (!SUPPRESSION_REASON.test(comment.value)) {
                  context.report({
                    loc: comment.loc,
                    messageId: "suppressionReason",
                  });
                }
                continue;
              }
              if (
                TOOL_DIRECTIVES.some((directive) =>
                  directive.test(comment.value),
                )
              ) {
                continue;
              }
              if (isDocComment(sourceCode, comment, exported, isAstro))
                continue;
              context.report({ loc: comment.loc, messageId: "comment" });
            }
          },
        };
      },
    },
  },
};
