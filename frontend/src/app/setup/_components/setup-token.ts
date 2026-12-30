/** Accepts the bare token or the whole link that the installer prints. */
export function setupTokenFromText(text: string): string {
  return text.trim().split('#token=').pop() ?? ''
}
