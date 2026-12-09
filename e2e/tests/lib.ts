// Helpers for the e2e tests: the accounts, calls to the testgem API for test
// data, and the controls of the stand-in services.

import { execFileSync } from 'node:child_process'
import path from 'node:path'
import { DatabaseSync } from 'node:sqlite'

import { type APIRequestContext, type Browser, type BrowserContext, test as base, expect, type Page, request } from '@playwright/test'

import type * as T from '../../web/src/api/types'
import { adminState, baseURL } from '../playwright.config'

export type { T }

// The pages of testgem have a content security policy: the browser loads
// scripts, styles, fonts and pictures from testgem only. A part of a screen
// that breaks the policy does not work for a person (a message with no
// style, a picture that does not show), but a test that finds elements by
// role can still pass. So each test fails when the browser reports such a
// part.
const policyErrors: string[] = []

/** Collects the reports of the browser about the content security policy, for the pages of this context. */
export function watchPolicy(context: BrowserContext): BrowserContext {
  context.on('console', (msg) => {
    if (msg.type() === 'error' && /Content Security Policy/i.test(msg.text())) policyErrors.push(`${msg.page()?.url() ?? ''}: ${msg.text()}`)
  })
  return context
}

/** The test function of each spec file: a test fails when a page breaks the content security policy. */
export const test = base.extend<{ policyGuard: void }>({
  policyGuard: [
    async ({ context }, use) => {
      policyErrors.length = 0
      watchPolicy(context)
      await use()
      expect(policyErrors, 'a page broke the content security policy of testgem (pagePolicy in internal/server/hardening.go)').toEqual([])
    },
    { auto: true },
  ],
})

/** The first account. first-start.setup.ts makes it in the browser. */
export const admin = { name: 'Maya Admin', email: 'maya@example.test', password: 'admin pass 123' }

export const aiStandIn = `http://127.0.0.1:${process.env.E2E_AI_PORT || 8790}`
export const githubStandIn = `http://127.0.0.1:${process.env.E2E_GITHUB_PORT || 8791}`
/** The key and the token that the stand-ins accept. */
export const goodAIKey = 'sk-ant-e2e-key-1234'
export const goodGitHubToken = 'ghp_good'

/** Calls the testgem API as one member. Use it to make test data fast; the test itself uses the screens. */
export class Api {
  constructor(private ctx: APIRequestContext) {}

  /** The API as the admin (the session that the setup project saved). */
  static async admin(): Promise<Api> {
    return new Api(await request.newContext({ baseURL, storageState: adminState }))
  }

  /** The API as another member, signed in with email and password. */
  static async as(email: string, password: string): Promise<Api> {
    const ctx = await request.newContext({ baseURL })
    const res = await ctx.post('/api/login', { data: { email, password } })
    expect(res.status(), `sign in as ${email}`).toBe(200)
    return new Api(ctx)
  }

  async call<R = unknown>(method: string, path: string, data?: unknown): Promise<R> {
    const res = await this.ctx.fetch('/api' + path, { method, data })
    const text = await res.text()
    expect(res.ok(), `${method} ${path} gave ${res.status()}: ${text}`).toBe(true)
    return (text ? JSON.parse(text) : undefined) as R
  }

  /** The saved session, for browser.newContext({ storageState }). */
  state() {
    return this.ctx.storageState()
  }

  dispose() {
    return this.ctx.dispose()
  }

  project(name: string, key: string, more: Partial<T.ProjectCreate> = {}) {
    return this.call<T.Project>('POST', '/projects', { name, key, ...more })
  }

  newCase(key: string, title: string, steps: [action: string, expected: string][] = [], more: Record<string, unknown> = {}) {
    return this.call<T.Case>('POST', `/projects/${key}/cases`, {
      title,
      steps: steps.map(([action, expected]) => ({ kind: 'inline', action, expected })),
      ...more,
    })
  }

  member(name: string, email: string, role: T.Role, password: string) {
    return this.call<T.User>('POST', '/users', { name, email, role, password })
  }

  /** A new API token of this member. Gives the secret. */
  async token(name = 'CI') {
    return (await this.call<T.Token>('POST', '/tokens', { name })).secret!
  }

  /** The AI inbox of a project. show: "" for the waiting proposals, "done" for the decided ones. */
  inbox(key: string, show: '' | 'done' = '') {
    return this.call<T.Inbox>('GET', `/projects/${key}/inbox?show=${show}`)
  }

  /** Asks the AI to draft cases from a text. */
  draft(key: string, text = 'Klarna must show for orders of $35 or more, and stay hidden below $35.') {
    return this.call<T.Queued>('POST', `/projects/${key}/ai/draft`, { text, issue: '', folder_id: null })
  }

  /** Uploads a picture as a step screenshot. Put the answer in the image field of a step. */
  async stepImage(key: string, name: string, buffer: Buffer, mimeType = 'image/png') {
    const res = await this.ctx.post(`/api/projects/${key}/step-images`, { multipart: { file: { name, mimeType, buffer } } })
    const text = await res.text()
    expect(res.status(), `the step screenshot gave ${res.status()}: ${text}`).toBe(201)
    return JSON.parse(text) as T.StepImage
  }

  /** Changes the AI settings of the install. */
  aiSettings(patch: Partial<T.AISettingsUpdate>) {
    return this.call<T.AISettings>('PATCH', '/admin/ai', patch)
  }

  /** Changes the embedding settings of the install. */
  embedSettings(patch: Partial<T.EmbedSettingsUpdate>) {
    return this.call<T.EmbedSettings>('PATCH', '/admin/embeddings', patch)
  }
}

export type ReportedTest = { title: string; tags?: string[]; status: 'passed' | 'failed' | 'flaky' | 'skipped'; error?: string; file?: string; line?: number }

let reports = 0

/**
 * Sends a Playwright report as the reporter package does, with an API token.
 * One call is one CI job with one shard, so testgem closes the run at once.
 * more changes fields of the report, for example shard_total: 2 to keep the run open.
 */
export async function sendReport(key: string, token: string, tests: ReportedTest[], more: Partial<T.PlaywrightReport> = {}): Promise<T.PlaywrightReceipt> {
  const res = await fetch(`${baseURL}/api/projects/${key}/playwright`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${token}` },
    body: JSON.stringify({
      project: key,
      run_key: `e2e-${Date.now()}-${++reports}`,
      run_type: '',
      run_name: '',
      branch: 'main',
      commit: '9c41e07',
      environment: '',
      shard: 1,
      shard_total: 1,
      tests: tests.map((t, i) => ({
        file: 'tests/checkout.spec.ts',
        line: 5 + i * 4,
        tags: [],
        browser: 'chromium',
        duration_ms: 1200,
        error: '',
        retries: 0,
        ...t,
      })),
      ...more,
    }),
  })
  const text = await res.text()
  expect(res.ok, `the Playwright report gave ${res.status}: ${text}`).toBe(true)
  return JSON.parse(text)
}

/** The smallest PNG picture: 1 pixel. */
export const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64')

/** The tests run on PostgreSQL with E2E_DB=postgres (make e2e-postgres), else on SQLite. */
export const onPostgres = process.env.E2E_DB === 'postgres'

/**
 * Runs SQL on the test database. Use it only for a state that no screen and
 * no API can make, for example "this AI task can try again now". sqlite is
 * the statement for SQLite, when it differs. The answer is one line for each
 * row, with | between the columns, as psql -At gives it.
 */
export function sql(statement: string, sqlite = statement) {
  if (onPostgres) {
    return execFileSync('docker', ['compose', 'exec', '-T', 'db', 'psql', '-U', 'testgem', '-d', 'testgem_e2e', '-v', 'ON_ERROR_STOP=1', '-qAt', '-c', statement], {
      cwd: path.resolve(import.meta.dirname, '../..'),
      encoding: 'utf8',
    }).trim()
  }
  const db = new DatabaseSync(path.resolve(import.meta.dirname, '../.data/testgem.db'))
  try {
    db.exec('pragma busy_timeout = 10000')
    const stmt = db.prepare(sqlite)
    if (stmt.columns().length === 0) {
      stmt.run()
      return ''
    }
    return stmt
      .all()
      .map((row) => Object.values(row).join('|'))
      .join('\n')
  } finally {
    db.close()
  }
}

async function post(url: string, data: unknown) {
  const res = await fetch(url, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(data) })
  expect(res.ok, `${url} gave ${res.status}`).toBe(true)
  return res.json()
}

/** Controls of the Claude API stand-in. */
export const fakeAI = {
  /** "": answer. "key": refuse the key. "busy": overloaded. "bad": refuse the request. */
  mode: (mode: '' | 'key' | 'busy' | 'bad') => post(`${aiStandIn}/__control`, { mode }),
  clear: () => post(`${aiStandIn}/__control`, { clear: true }),
  /** What testgem sent to the model. */
  requests: async (): Promise<{ key: string; model: string; system: string; user: string; required: string[]; images: number }[]> =>
    (await fetch(`${aiStandIn}/__requests`)).json(),
}

/** The embedding stand-in (Voyage AI and Gemini), on the port of the Claude API. A key with "wrong" in it is refused. */
export const fakeEmbeddings = {
  /** What testgem sent. model is the model of Voyage, or the path of the Gemini call. */
  requests: async (): Promise<{ key: string; provider: string; model: string; texts: string[]; query?: boolean }[]> => (await fetch(`${aiStandIn}/__embeddings`)).json(),
}

export type FakeIssue = { number: number; title: string; body?: string; label?: string; state?: 'open' | 'closed' }

/** Controls of the GitHub API stand-in. Its one repository is acme/shop. */
export const fakeGitHub = {
  reset: () => post(`${githubStandIn}/__control`, { reset: true }),
  issues: (...issues: FakeIssue[]) => post(`${githubStandIn}/__control`, { issues }),
  files: (files: Record<string, string>) => post(`${githubStandIn}/__control`, { files }),
  /** The newest commit of the repository, and the files that changed up to it. */
  commit: (sha: string, changed: string[] = []) => post(`${githubStandIn}/__control`, { commit: { sha, changed } }),
  /** true: GitHub refuses each token from now on, as for a token that expired or that someone revoked. */
  refuse: (refuse: boolean) => post(`${githubStandIn}/__control`, { refuse }),
  /** The issues that testgem filed. */
  created: async (): Promise<{ title: string; body: string; labels?: string[] }[]> => (await fetch(`${githubStandIn}/__created`)).json(),
}

// ---- browser helpers ----------------------------------------------------------

/** A browser page with no session. Close its context at the end of the test. */
export async function signedOutPage(browser: Browser) {
  const context = watchPolicy(await browser.newContext({ storageState: { cookies: [], origins: [] } }))
  return context.newPage()
}

/** Fills the sign-in form and sends it. It does not wait for the result, because a test can expect a refusal. */
export async function signIn(page: Page, email: string, password: string) {
  await page.goto('/login')
  await page.getByLabel('Work email').fill(email)
  await page.getByLabel('Password').fill(password)
  await page.getByRole('button', { name: 'Sign in' }).click()
}

/** A browser page that is signed in as the member. Close its context at the end of the test. */
export async function pageAs(browser: Browser, email: string, password: string) {
  const api = await Api.as(email, password)
  const context = watchPolicy(await browser.newContext({ storageState: await api.state() }))
  await api.dispose()
  return context.newPage()
}

/** The menu on the left. */
export const mainMenu = (page: Page) => page.getByRole('navigation', { name: 'Main' })
