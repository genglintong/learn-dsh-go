// Render the current grant. On replay these texts only establish freshness.
export function renderPolicy(cwd: string, mode: string, approval: string, additional: readonly string[]) {
  const prompt =
    approval === 'never'
      ? 'Approval prompts are disabled in this session: actions that require approval are rejected automatically — do not request sandbox escalation (do not set `sandbox_permissions`).'
      : 'Approval prompts are enabled in this session: operations that require approval may ask through the configured answerers; without an available answerer, the request fails closed.';
  const roots = [...new Set(additional)];
  const extra = roots.length
    ? ' Additional writable directories: ' +
      JSON.stringify(roots) +
      '. On Windows, these additional grants apply to file tools only, not sandboxed processes.'
    : '';
  const sandbox =
    mode === 'read-only'
      ? 'Current DSH file policy: read-only. Any available operation enforced by the DSH file sandbox cannot modify files in the standing mode. Do not refuse a required modification from this policy alone: try an available tool normally and follow any denial and escalation guidance it returns.'
      : mode === 'danger-full-access'
        ? 'Current DSH file policy: danger-full-access. The DSH file sandbox does not restrict file modifications by available operations.'
        : 'Current DSH file policy: workspace-write. Any available operation enforced by the DSH file sandbox may modify files under the session workspace: ' +
          JSON.stringify(cwd) +
          '.' +
          extra +
          ' Some platform temporary areas may also be writable.';
  return [
    { name: 'sandbox:policy', text: sandbox },
    { name: 'approval:policy', text: prompt },
  ];
}
