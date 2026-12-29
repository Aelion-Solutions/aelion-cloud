/**
 * One stream per tab, shared by every component that needs it. Subscribers that
 * join in the same tick are served by a single request, and the stream is only
 * reopened when a new subscriber needs more than it already delivers.
 */

export interface SharedStreamSession<Request> {
  request: Request
  signal: AbortSignal
}

export interface SharedStreamOptions<Subscriber, Request> {
  buildRequest: (subscribers: readonly Subscriber[]) => Request
  /** Whether a stream opened with `open` already serves a subscriber that just joined. */
  serves: (open: Request, joined: Subscriber) => boolean
  /** Keeps the stream alive until the signal aborts; returning means it gave up. */
  run: (session: SharedStreamSession<Request>) => Promise<void>
  /** Called for a subscriber that joined a stream which stays open. */
  onJoin?: (subscriber: Subscriber) => void
}

export class SharedStream<Subscriber, Request> {
  private readonly subscribers = new Set<Subscriber>()
  private readonly joined = new Set<Subscriber>()
  private controller: AbortController | null = null
  private request: Request | null = null
  private scheduled = false

  constructor(private readonly options: SharedStreamOptions<Subscriber, Request>) {}

  /** Snapshot, so subscribers may leave while an event is being delivered. */
  current(): Subscriber[] {
    return [...this.subscribers]
  }

  add(subscriber: Subscriber): () => void {
    this.subscribers.add(subscriber)
    this.joined.add(subscriber)
    this.schedule()
    return () => {
      this.subscribers.delete(subscriber)
      this.joined.delete(subscriber)
      if (this.subscribers.size === 0) this.stop()
    }
  }

  /** Closes the stream; it opens again when the next subscriber joins. */
  stop(): void {
    this.controller?.abort()
    this.controller = null
    this.request = null
  }

  private schedule(): void {
    if (this.scheduled) return
    this.scheduled = true
    queueMicrotask(() => {
      this.scheduled = false
      this.flush()
    })
  }

  private flush(): void {
    const joined = [...this.joined]
    this.joined.clear()
    if (joined.length === 0) return

    const open = this.request
    if (open !== null && joined.every((subscriber) => this.options.serves(open, subscriber))) {
      for (const subscriber of joined) this.options.onJoin?.(subscriber)
      return
    }

    this.stop()
    const controller = new AbortController()
    const request = this.options.buildRequest(this.current())
    this.controller = controller
    this.request = request
    void this.options.run({ request, signal: controller.signal }).finally(() => {
      if (this.controller === controller) this.stop()
    })
  }
}
