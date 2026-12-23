export interface TemplateVersionOption {
  version: string
  label: string
}

export function buildTemplateVersionOptions(
  availableVersions: TemplateVersionOption[],
  savedVersion?: string,
): TemplateVersionOption[] {
  const normalizedSaved = savedVersion?.trim()
  if (!normalizedSaved) {
    return availableVersions
  }

  if (availableVersions.some((entry) => entry.version === normalizedSaved)) {
    return availableVersions
  }

  return [
    { version: normalizedSaved, label: `Minecraft ${normalizedSaved} (saved)` },
    ...availableVersions,
  ]
}
