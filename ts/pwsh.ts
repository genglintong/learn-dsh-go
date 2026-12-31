import { lstatSync } from 'node:fs';
import { win32 } from 'node:path';
import { pwshPreamble } from './pwsh-schema.js';

export function candidatePowerShellPaths(env: NodeJS.ProcessEnv): string[] {
  const search = (env.PATH ?? '')
    .split(';')
    .map((dir) => dir.trim().replace(/^"|"$/g, ''))
    .filter((p) => win32.isAbsolute(p));
  return [
    win32.join(env.ProgramFiles || 'C:\\Program Files', 'PowerShell', '7', 'pwsh.exe'),
    ...search.map((p) => win32.join(p, 'pwsh.exe')),
    win32.join(env.SystemRoot || 'C:\\Windows', 'System32', 'WindowsPowerShell', 'v1.0', 'powershell.exe'),
  ];
}

export function resolvePowerShell(configured?: string): string {
  if (configured) return configured;
  if (process.platform === 'win32') {
    for (const name of candidatePowerShellPaths(process.env)) {
      try {
        const entry = lstatSync(name);
        if (entry.isFile() || entry.isSymbolicLink()) return name;
      } catch {
        /* installation not present */
      }
    }
  }
  return 'pwsh';
}

export function powerCommand(command: string, configured?: string): [string, string[]] {
  return [
    resolvePowerShell(configured),
    ['-NoLogo', '-NoProfile', '-NonInteractive', '-Command', pwshPreamble + command],
  ];
}

export const privateHistory = 'if (Get-Module PSReadLine) { Set-PSReadLineOption -HistorySaveStyle SaveNothing }; ';

export function powerEnvironment(source: NodeJS.ProcessEnv) {
  const env: NodeJS.ProcessEnv = {};
  for (const [name, value] of Object.entries(source)) {
    if (
      !/^(?:PS1|PROMPT_COMMAND|PSMODULEPATH|BASH_ENV|NO_COLOR|PAGER|GIT_PAGER|POWERSHELL_TELEMETRY_OPTOUT|POWERSHELL_UPDATECHECK)$/i.test(
        name
      )
    )
      env[name] = value;
  }
  return {
    ...env,
    NO_COLOR: '1',
    PAGER: 'cat',
    GIT_PAGER: 'cat',
    POWERSHELL_TELEMETRY_OPTOUT: '1',
    POWERSHELL_UPDATECHECK: 'Off',
  };
}

export function wrapPowerShell(command: string, start: string, end: string) {
  const escapes: Record<string, string> = { '`': '``', '"': '`"', $: '`$', '\r': '', '\n': '`n', '\x1b': '`e' };
  const body = command.replace(/[`"$\r\n\x1b]/g, (ch) => escapes[ch]!);
  return (
    "Write-Output '" +
    start +
    '\'; $LASTEXITCODE = $null; $__s = 1; try { Invoke-Expression "' +
    body +
    '"; $__ok = $? } catch { $__ok = $false }; if ($null -ne $LASTEXITCODE) { $__s = [int]$LASTEXITCODE } else { $__s = if ($__ok) { 0 } else { 1 } }; Write-Output (\'' +
    end +
    "' + $__s)"
  );
}
