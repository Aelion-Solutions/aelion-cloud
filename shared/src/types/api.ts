/** REST API envelope (panel JSON responses). */

export interface ApiError {
  code: string
  message: string
  details?: unknown
}

export interface ApiResponse<T = unknown> {
  success: boolean
  data?: T
  error?: ApiError
  meta?: {
    page?: number
    limit?: number
    total?: number
    totalPages?: number
  }
}

export interface DaemonActionResult<T = unknown> {
  success: boolean
  data?: T
  error?: string
}
