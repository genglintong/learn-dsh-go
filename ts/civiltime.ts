const zoneName = /^[A-Za-z][A-Za-z0-9_+.-]*(?:\/[A-Za-z0-9_+.-]+)+$/;

export function canonicalTimeZone(value: string): string | undefined {
  if (value === 'UTC' || (value.trim() === value && zoneName.test(value))) {
    try {
      const canonical = new Intl.DateTimeFormat('en-US', { timeZone: value }).resolvedOptions().timeZone;
      if (canonical === 'UTC' || zoneName.test(canonical)) return canonical;
    } catch {
      // Intl rejects unknown IANA names.
    }
  }
}
