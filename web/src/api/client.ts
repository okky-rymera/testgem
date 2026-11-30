// The one place that talks to the Go server.

export class ApiError extends Error {
  status: number
  /** The form field the error is about, when the server names one. */
  field?: string

  constructor(status: number, message: string, field?: string) {
    super(message)
    this.status = status
    this.field = field
  }
}

export async function api<T>(method: string, path: string, body?: unknown): Promise<T> {
  let res: Response
  try {
    res = await fetch('/api' + path, {
      method,
      headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch {
    throw new ApiError(0, 'The server does not answer. Check your connection.')
  }
  if (res.status === 204) return undefined as T
  let data: unknown
  try {
    data = await res.json()
  } catch {
    throw new ApiError(res.status, 'The server gave an answer that testgem cannot read.')
  }
  if (!res.ok) {
    const e = data as { error?: string; field?: string }
    throw new ApiError(res.status, e.error ?? 'Something went wrong.', e.field)
  }
  return data as T
}

/** The text to show for any thrown value. */
export function errorText(err: unknown): string {
  return err instanceof Error ? err.message : 'Something went wrong.'
}
