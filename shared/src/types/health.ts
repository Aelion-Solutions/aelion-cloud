/** Client health beacon types (POST as plain JSON, not proto). */

export const CLIENT_HEALTH_EVENT_TYPE_STRING_OPTIONS = [
  'error',
  'warning',
  'performance',
  'network',
] as const

export type ClientHealthEventTypeString = (typeof CLIENT_HEALTH_EVENT_TYPE_STRING_OPTIONS)[number]

export interface ClientHealthEvent {
  eventType: ClientHealthEventTypeString
  message: string
  url?: string
  userAgent?: string
  metadata?: Record<string, unknown>
}
