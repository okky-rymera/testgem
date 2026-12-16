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

async function request(method: string, path: string, body?: unknown, headers?: Record<string, string>): Promise<Response> {
  try {
    return await fetch('/api' + path, {
      method,
      headers: body === undefined ? headers : { 'Content-Type': 'application/json', ...headers },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch {
    throw new ApiError(0, 'The server does not answer. Check your connection.')
  }
}

async function read<T>(res: Response): Promise<T> {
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

export async function api<T>(method: string, path: string, body?: unknown): Promise<T> {
  return read<T>(await request(method, path, body))
}

let kept: { path: string; tag: string; data: unknown } | null = null

/**
 * GET for a large answer that the screen asks again every few seconds. It keeps the last answer with its tag
 * (ETag) and sends the tag. While nothing changed, the server answers 304 with no content, and this gives the
 * kept answer. It keeps one answer: the one of the page that is open.
 */
export async function apiKept<T>(path: string): Promise<T> {
  const old = kept?.path === path ? kept : null
  const res = await request('GET', path, undefined, old ? { 'If-None-Match': old.tag } : undefined)
  if (res.status === 304 && old) return old.data as T
  const data = await read<T>(res)
  const tag = res.headers.get('ETag')
  kept = tag ? { path, tag, data } : null
  return data
}

/** The text to show for any thrown value. */
export function errorText(err: unknown): string {
  return err instanceof Error ? err.message : 'Something went wrong.'
}
