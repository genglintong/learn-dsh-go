import { extname } from 'node:path';
import { chunks, projectGrant, sameVersion, target, type ProjectAccess } from './project-disk.js';
import { FileError } from './project-window.js';
type ToolArguments = Record<string, unknown>;

export const documentTools = ['document_convert', 'document_recalculate', 'document_render'];
const families = [
  { input: ['doc', 'docx', 'odt'], output: ['pdf', 'docx', 'odt', 'txt'] },
  { input: ['xls', 'xlsx', 'ods'], output: ['pdf', 'xlsx', 'ods', 'csv'] },
  { input: ['ppt', 'pptx', 'odp'], output: ['pdf', 'pptx', 'odp'] },
  { input: ['pdf'], output: [] },
];
export type DocumentInput = {
  op: string;
  input: string;
  ext: string;
  format: string;
  pages?: number[];
  sheet?: string;
  range?: string;
  renderer?: string;
  dpi?: number;
};
export class OfficeProblem extends Error {
  constructor(
    readonly code: string,
    message: string
  ) {
    super(message);
  }
}
export function problem(code: string, text: string): never {
  throw new OfficeProblem('OFFICE_' + code, text);
}
function invalid(text: string): never {
  throw new OfficeProblem('INVALID_ARGS', text);
}
export function parseCommand(name: string, args: ToolArguments): DocumentInput {
  const { input, format, sheet, dpi, renderer, pages, range } = args;
  const op = name.slice('document_'.length);
  if (typeof input !== 'string' || !input.length) invalid('input must be a string');
  const render = op === 'render';
  const recalculate = op === 'recalculate';
  for (const [key, value] of Object.entries(args)) {
    if (key === 'input') continue;
    if (['pages', 'range', 'renderer', 'dpi'].includes(key)) {
      if (!render) invalid(key + ' applies only to document_render');
    } else if (key === 'sheet') {
      if (recalculate) invalid('sheet applies only to document_render or document_convert');
    } else if (key === 'format') {
      if (render) invalid('format applies only to document_convert or document_recalculate');
    } else invalid(name + ' does not accept ' + key);
    if (key !== 'pages' && key !== 'dpi' && typeof value !== 'string') invalid(key + ' must be a string');
  }
  const ext = extname(input).slice(1).toLowerCase();
  const family = families.find((f) => f.input.includes(ext));
  const spreadsheet = family === families[1];
  if (recalculate && !spreadsheet)
    invalid(`cannot recalculate "${input}": recalculate accepts xls, xlsx, or ods workbooks`);
  if (!family || (!render && ext === 'pdf')) {
    const types = render
      ? 'doc, docx, odt, xls, xlsx, ods, ppt, pptx, odp, or pdf'
      : 'doc, docx, odt, xls, xlsx, ods, ppt, pptx, or odp';
    invalid(`cannot ${op} "${input}": ${op} accepts ${types} files`);
  }
  if (render) {
    if (pages !== undefined) {
      if (spreadsheet) invalid('pages does not apply to spreadsheets; select sheet and range instead');
      if (
        !Array.isArray(pages) ||
        !pages.length ||
        pages.some((n) => !Number.isSafeInteger(n) || n < 1) ||
        new Set(pages).size !== pages.length
      )
        invalid('pages must list distinct one-based page numbers');
    }
    if (sheet !== undefined && !spreadsheet) invalid('sheet applies only to spreadsheets');
    if (range !== undefined && sheet === undefined) invalid('range requires sheet');
    if (dpi !== undefined && (typeof dpi !== 'number' || !Number.isSafeInteger(dpi) || dpi < 24 || dpi > 600))
      invalid('dpi must be an integer from 24 to 600');
    if (renderer === 'poppler' && ext !== 'pdf')
      invalid('renderer poppler renders only pdf; omit renderer or choose libreoffice');
    if (renderer !== undefined && renderer !== 'poppler' && renderer !== 'libreoffice')
      invalid('renderer must be poppler or libreoffice');
  } else {
    if (recalculate) {
      if (format !== 'xlsx' && format !== 'ods') invalid('format must be xlsx or ods');
    } else if (typeof format !== 'string' || !family.output.includes(format))
      invalid(
        `cannot convert "${input}" to ${String(format ?? '')}: this file converts to ${family.output.join(', ')}`
      );
    if (sheet !== undefined && format !== 'csv') invalid('sheet applies only to CSV conversion');
  }
  if (typeof sheet === 'string' && !sheet.trim()) invalid('sheet must be an exact worksheet name');
  return { op, ext, input, format: format ?? '', sheet, range, dpi, renderer, pages } as DocumentInput;
}

export async function snapshot(access: ProjectAccess, input: string, signal: AbortSignal) {
  const grant = projectGrant(access, input);
  const t = await target(grant.cwd, grant.path);
  const { path, info } = t;
  if (!info) throw new FileError('FS_NOT_FOUND', `cannot read "${path}": not found`);
  if (!info.isFile()) throw new FileError('FS_NOT_REGULAR_FILE', `cannot read "${path}": not a regular file`);
  const parts: Buffer[] = [];
  let total = 0;
  const limit = 50 << 20;
  if (info.size > limit) problem('INPUT_TOO_LARGE', 'The source exceeds the reserved byte capacity.');
  for await (const part of chunks(t, signal, limit)) {
    if ((total += part.length) > limit) problem('INPUT_TOO_LARGE', 'The source exceeds the reserved byte capacity.');
    parts.push(Buffer.from(part));
  }
  if (total !== Number(info.size) || !sameVersion(info, (await target(grant.cwd, grant.path)).info))
    problem('SOURCE_CHANGED', 'The source changed.');
  return { path, bytes: Buffer.concat(parts, total) };
}
