// Executed only by the isolated program worker. Never import the user's program.
import ts from 'typescript';
import type { ProgramConfig } from './ptc-config.js';

export function compile(src: string, c: ProgramConfig, previous: string[]) {
  if (Buffer.byteLength(src) > Math.min(1 << 20, c.maxMessageBytes)) throw Error('program exceeds input limit');
  const ast = ts.createSourceFile('program.ts', src, ts.ScriptTarget.ESNext, true, ts.ScriptKind.TS);
  function inspect(node: ts.Node, top: boolean) {
    if (
      ts.isEnumDeclaration(node) ||
      ts.isModuleDeclaration(node) ||
      ts.isImportDeclaration(node) ||
      ts.isExportDeclaration(node) ||
      ts.isExportAssignment(node) ||
      ts.isImportEqualsDeclaration(node) ||
      node.kind === ts.SyntaxKind.ImportKeyword ||
      (ts.isMetaProperty(node) && node.keywordToken === ts.SyntaxKind.ImportKeyword)
    ) {
      throw Error('Only erasable TypeScript without module loading is supported');
    }
    if (top && ts.isReturnStatement(node) && c.executionMode !== 'per-call')
      throw Error('Return statement is not allowed here');
    ts.forEachChild(node, (child) => inspect(child, top && !ts.isFunctionLike(node)));
  }
  inspect(ast, true);
  const converted = ts.transpileModule(src, {
    fileName: 'program.ts',
    reportDiagnostics: true,
    compilerOptions: {
      target: ts.ScriptTarget.ESNext,
      module: ts.ModuleKind.ESNext,
      removeComments: true,
      erasableSyntaxOnly: true,
    },
  });
  if (converted.diagnostics?.some((d) => d.category === ts.DiagnosticCategory.Error))
    throw Error('Invalid TypeScript program');
  const code = converted.outputText;
  const declared = new Set<string>();
  const remember = (id: ts.BindingName) => {
    if (ts.isIdentifier(id)) declared.add(id.text);
    else for (const item of id.elements) if (ts.isBindingElement(item)) remember(item.name);
  };
  if (c.executionMode === 'persistent-in-memory' || c.scriptPersistence) {
    const js = ts.createSourceFile('program.js', code, ts.ScriptTarget.ESNext, true, ts.ScriptKind.JS);
    for (const statement of js.statements) {
      if ((ts.isFunctionDeclaration(statement) || ts.isClassDeclaration(statement)) && statement.name)
        remember(statement.name);
      if (ts.isVariableStatement(statement))
        for (const item of statement.declarationList.declarations) remember(item.name);
    }
  }
  if (c.executionMode === 'vm-script' && previous.some((name) => declared.has(name)))
    throw Error('Identifier has already been declared');
  const inherit = previous.filter((name) => !declared.has(name));
  const names = [...declared, ...inherit];
  let register = '__captureBinding';
  while (code.includes(register) || names.includes(register)) register += '_';
  const setup = names.map((name) => register + '(' + JSON.stringify(name) + ',()=>' + name + ');').join('\n');
  return {
    inherit,
    names,
    body:
      '(async function(' + [register, ...inherit].join(',') + '){\n"use strict";\n' + setup + '\n' + code + '\n})',
  };
}
