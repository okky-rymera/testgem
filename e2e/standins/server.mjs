// Local stand-ins for the outside services of testgem: the Claude API, the
// embedding APIs of Voyage AI and Gemini (on the port of the Claude API), and
// the GitHub API. The e2e tests point the test server to these addresses, so
// no real key or token is necessary.
//
// Each stand-in has control addresses under /__ that the tests use to set
// its data and to read what testgem sent.

import { createHash } from 'node:crypto'
import http from 'node:http'

const AI_PORT = Number(process.env.E2E_AI_PORT || 8790)
const GITHUB_PORT = Number(process.env.E2E_GITHUB_PORT || 8791)

/** The hash of a file content, as GitHub gives one for each file. */
const blobSHA = (text) => createHash('sha1').update(text).digest('hex')

function readBody(req) {
  return new Promise((resolve) => {
    let raw = ''
    req.on('data', (c) => (raw += c))
    req.on('end', () => {
      try {
        resolve(raw ? JSON.parse(raw) : {})
      } catch {
        resolve({})
      }
    })
  })
}

function send(res, status, body) {
  res.writeHead(status, { 'Content-Type': 'application/json' })
  res.end(JSON.stringify(body))
}

// ---- Claude API -------------------------------------------------------------

const ai = {
  // "": answer. "key": refuse the key. "busy": overloaded. "bad": refuse the request.
  mode: '',
  requests: [],
}

const aiErrors = {
  key: [401, 'authentication_error', 'invalid x-api-key'],
  busy: [529, 'overloaded_error', 'Overloaded'],
  bad: [400, 'invalid_request_error', 'the schema is not valid'],
}

function oneCase(title) {
  return {
    title,
    preconditions: [],
    priority: 'medium',
    tags: ['ai'],
    steps: [{ action: 'Do the thing.', expected: 'It works.' }],
    why: 'It covers the text.',
  }
}

/** The answer for a request. It looks at the fields that the JSON schema requires, to know the task. */
function aiAnswer(required, user) {
  const has = (name) => required.includes(name)
  if (has('ok')) return { ok: true }
  if (has('cases')) return { cases: [oneCase('Klarna shows for orders of $35 or more'), oneCase('Klarna is hidden below $35')] }
  if (has('groups')) {
    const groups = []
    for (const part of user.split('\nFailure ').slice(1)) {
      const id = Number((part.match(/^\d+/) || ['0'])[0])
      groups.push({
        label: part.includes('ECONNREFUSED') ? 'environment' : 'product_bug',
        confidence: part.includes('unclear') ? 40 : 95,
        title: 'Cause',
        why: 'The error says so.',
        failures: [id],
      })
    }
    return { summary: 'The stand-in sorted the failures.', groups }
  }
  if (has('guide_steps')) {
    // The check of a changed test: the test follows the case only when its code now has "same meaning" in it.
    // Else step 1 is the problem.
    const follows = (user.split('<<<NOW')[1] ?? '').includes('same meaning')
    const guide = (user.split('\nSteps:\n')[1] ?? '').split('\n\n')[0]
    return {
      guide_steps: [...guide.matchAll(/^(\d+)\. /gm)].map((m, i) => ({ step: Number(m[1]), ok: follows || i > 0, problem: follows || i > 0 ? '' : 'Not in the test.' })),
      other: [],
      why: follows ? 'The test does what the case says.' : 'The test does not do what the case says.',
    }
  }
  if (has('changed'))
    return {
      changed: !user.includes('no real change'),
      summary: 'Added the wait for the payment frame',
      why: 'The test waits now.',
      steps: [{ action: 'Select Pay now and wait for the payment frame.', expected: 'The order is confirmed.', shared_number: null }],
    }
  if (has('body')) return { title: 'Order page shows the wrong currency', body: '## What happens\nWrong currency.' }
  if (has('picks')) {
    // A case is picked when its line has the name of a changed file ("src/cart.ts" gives "cart").
    const files = [...user.matchAll(/^- (\S*?([a-z]+)\.[a-z.]+) \(/gm)].map((m) => ({ path: m[1], word: m[2] }))
    const picks = []
    for (const m of user.matchAll(/^(\d+) \| (.*)$/gm)) {
      const file = files.find((f) => m[2].toLowerCase().includes(f.word))
      if (file) picks.push({ number: Number(m[1]), why: `${file.path} changed.` })
    }
    return { picks }
  }
  if (has('ratings')) {
    // A case with "look" in its title needs a person. The others are ready.
    const ratings = [...user.matchAll(/^Case (\d+): (.*)$/gm)].map((m) => ({
      number: Number(m[1]),
      ready: !m[2].includes('look'),
      reason: m[2].includes('look') ? 'A person must judge how the page looks.' : 'Each step is exact and each result shows on the page.',
    }))
    return { ratings }
  }
  if (has('week_summary')) return { week_summary: 'One run of this week did not meet its pass rule. One failure has no cause yet.' }
  if (has('new_steps'))
    return {
      new_steps: [
        { action: 'Enter an expired card and select Pay now.', expected: 'The page says that the card is expired.' },
        { action: 'Select another card.', expected: 'The order is confirmed.' },
      ],
    }
  if (has('criteria'))
    return {
      criteria: [
        { text: 'The default saved card is selected.', step: 1, note: 'Step 1 selects the card.' },
        { text: 'An expired saved card cannot be used.', step: 0, note: 'No step uses an expired card.' },
      ],
    }
  if (has('rows')) {
    const row = (why, pairs) => ({ why, values: Object.entries(pairs).map(([name, value]) => ({ name, value })) })
    return {
      rows: [
        row('An expired card must be refused.', { card: 'Visa expired', cvc: '999' }),
        row('The bank asks for a second check.', { card: 'Mastercard 3-D Secure' }),
      ],
    }
  }
  return oneCase('Check a gift card balance')
}

/** How many pictures the request has. */
function countImages(body) {
  let n = 0
  for (const m of body?.messages ?? []) if (Array.isArray(m.content)) n += m.content.filter((b) => b.type === 'image').length
  return n
}

function findRequired(body) {
  const schema = body?.output_config?.format?.schema ?? body?.output_format?.schema
  return Array.isArray(schema?.required) ? schema.required : []
}

// ---- Embeddings (Voyage AI and Gemini, on the port of the Claude API) ------

const embeds = { requests: [] }

/** A vector of the words of the text, so that texts with the same words are near. */
function wordVector(text) {
  const v = new Array(64).fill(0)
  v[0] = 0.01
  for (const w of String(text).toLowerCase().split(/[^\p{L}\p{N}]+/u)) {
    if (w.length < 3) continue
    v[1 + (parseInt(createHash('md5').update(w).digest('hex').slice(0, 8), 16) % 63)]++
  }
  const n = Math.hypot(...v)
  return v.map((x) => x / n)
}

function embedRequest(req, url, body) {
  const key = String(req.headers['x-goog-api-key'] || String(req.headers.authorization || '').replace(/^Bearer /, ''))
  if (url.pathname === '/v1/embeddings') {
    const texts = Array.isArray(body.input) ? body.input : [body.input]
    embeds.requests.push({ key, provider: 'voyage', model: body.model, texts, query: body.input_type === 'query' })
    if (key.includes('wrong')) return [401, { detail: 'Provided API key is invalid.' }]
    return [200, { object: 'list', data: texts.map((t, index) => ({ object: 'embedding', embedding: wordVector(t), index })), model: body.model, usage: { total_tokens: texts.length * 10 } }]
  }
  const texts = (body.requests || []).map((r) => r.content?.parts?.[0]?.text || '')
  embeds.requests.push({ key, provider: 'google', model: url.pathname, texts })
  if (key.includes('wrong')) return [400, { error: { code: 400, message: 'API key not valid. Please pass a valid API key.', status: 'INVALID_ARGUMENT' } }]
  return [200, { embeddings: texts.map((t) => ({ values: wordVector(t) })), usageMetadata: { promptTokenCount: texts.length * 10 } }]
}

const aiServer = http.createServer(async (req, res) => {
  const url = new URL(req.url, 'http://x')
  const body = await readBody(req)
  if (url.pathname === '/__control') {
    if (typeof body.mode === 'string') ai.mode = body.mode
    if (body.clear) ai.requests = []
    return send(res, 200, { mode: ai.mode })
  }
  if (url.pathname === '/__requests') return send(res, 200, ai.requests)
  if (url.pathname === '/__embeddings') return send(res, 200, embeds.requests)
  if (req.method === 'POST' && (url.pathname === '/v1/embeddings' || url.pathname.endsWith(':batchEmbedContents'))) {
    const [status, answer] = embedRequest(req, url, body)
    return send(res, status, answer)
  }
  if (req.method === 'POST' && url.pathname === '/v1/messages') {
    const key = String(req.headers['x-api-key'] || String(req.headers.authorization || '').replace(/^Bearer /, ''))
    if (process.env.E2E_AI_RAW) console.log('headers', req.headers)
    const user = (body.messages || [])
      .flatMap((m) => (typeof m.content === 'string' ? [m.content] : (m.content || []).map((b) => b.text || '')))
      .join('\n')
    const system = typeof body.system === 'string' ? body.system : (body.system || []).map((b) => b.text || '').join('\n')
    ai.requests.push({ key, model: body.model, system, user, required: findRequired(body), images: countImages(body), raw: process.env.E2E_AI_RAW ? body : undefined })
    // A key with "wrong" in it is always refused. This lets a test type a bad key in the screen.
    const mode = key.includes('wrong') ? 'key' : ai.mode
    if (aiErrors[mode]) {
      const [status, type, message] = aiErrors[mode]
      return send(res, status, { type: 'error', error: { type, message } })
    }
    return send(res, 200, {
      id: 'msg_standin',
      type: 'message',
      role: 'assistant',
      model: body.model,
      content: [{ type: 'text', text: JSON.stringify(aiAnswer(findRequired(body), user)) }],
      stop_reason: 'end_turn',
      stop_sequence: null,
      usage: { input_tokens: 1000, output_tokens: 500, cache_creation_input_tokens: 0, cache_read_input_tokens: 0 },
    })
  }
  send(res, 404, { type: 'error', error: { type: 'not_found_error', message: `no stand-in for ${req.method} ${url.pathname}` } })
})

// ---- GitHub API -------------------------------------------------------------

const GOOD_TOKEN = 'ghp_good'
const REPO = '/repos/acme/shop'

const gh = {
  issues: {}, // number -> issue, with the extra field "label"
  files: {}, // path -> text
  created: [], // the issues that testgem filed
  head: '', // the newest commit
  changed: [], // the paths of the files that a compare gives
  refuse: false, // GitHub refuses each token, as for a token that expired
}

const ghServer = http.createServer(async (req, res) => {
  const url = new URL(req.url, 'http://x')
  const path = decodeURIComponent(url.pathname)
  const body = await readBody(req)

  if (path === '/__control') {
    if (body.reset) Object.assign(gh, { issues: {}, files: {}, created: [], head: '', changed: [], refuse: false })
    if (typeof body.refuse === 'boolean') gh.refuse = body.refuse
    for (const issue of body.issues || [])
      gh.issues[issue.number] = {
        state: 'open',
        label: '',
        body: '',
        html_url: `https://github.test/acme/shop/issues/${issue.number}`,
        updated_at: new Date().toISOString(),
        ...issue,
      }
    Object.assign(gh.files, body.files || {})
    if (body.commit) Object.assign(gh, { head: body.commit.sha, changed: body.commit.changed })
    return send(res, 200, { ok: true })
  }
  if (path === '/__created') return send(res, 200, gh.created)

  if (req.headers.authorization !== `Bearer ${GOOD_TOKEN}` || gh.refuse) return send(res, 401, { message: 'Bad credentials' })
  if (req.method === 'GET' && path === '/user') return send(res, 200, { login: 'maya' })
  if (req.method === 'GET' && path === REPO) return send(res, 200, { full_name: 'acme/shop' })
  if (req.method === 'GET' && path === `${REPO}/issues`) {
    const label = url.searchParams.get('labels')
    return send(res, 200, Object.values(gh.issues).filter((i) => i.label === label && i.state === 'open'))
  }
  if (req.method === 'POST' && path === `${REPO}/issues`) {
    gh.created.push(body)
    const number = 500 + gh.created.length - 1
    return send(res, 201, { number, title: body.title, state: 'open', html_url: `https://github.test/acme/shop/issues/${number}` })
  }
  const issue = path.match(/^\/repos\/acme\/shop\/issues\/(\d+)$/)
  if (req.method === 'GET' && issue) {
    const found = gh.issues[issue[1]]
    return found ? send(res, 200, found) : send(res, 404, { message: 'Not Found' })
  }
  // With no commit set, the default branch has the commit "main".
  if (req.method === 'GET' && path.startsWith(`${REPO}/commits/`)) return send(res, 200, { sha: gh.head || 'main' })
  // The list of files of a commit (each commit has the files of now), and a file by the hash of its content.
  if (req.method === 'GET' && path.startsWith(`${REPO}/git/trees/`))
    return send(res, 200, {
      truncated: false,
      tree: Object.entries(gh.files).map(([p, text]) => ({ path: p, type: 'blob', sha: blobSHA(text), size: Buffer.byteLength(text) })),
    })
  if (req.method === 'GET' && path.startsWith(`${REPO}/git/blobs/`)) {
    const sha = path.slice(`${REPO}/git/blobs/`.length)
    const text = Object.values(gh.files).find((t) => blobSHA(t) === sha)
    if (text === undefined) return send(res, 404, { message: 'Not Found' })
    return send(res, 200, { encoding: 'base64', content: Buffer.from(text).toString('base64') })
  }
  if (req.method === 'GET' && path.startsWith(`${REPO}/compare/`))
    return send(res, 200, { files: gh.changed.map((filename) => ({ filename, status: 'modified' })) })
  if (req.method === 'GET' && path.startsWith(`${REPO}/contents/`)) {
    const text = gh.files[path.slice(`${REPO}/contents/`.length)]
    if (text === undefined) return send(res, 404, { message: 'Not Found' })
    return send(res, 200, { encoding: 'base64', content: Buffer.from(text).toString('base64') })
  }
  send(res, 404, { message: 'Not Found' })
})

aiServer.listen(AI_PORT, '127.0.0.1')
ghServer.listen(GITHUB_PORT, '127.0.0.1', () => console.log(`stand-ins: Claude API on :${AI_PORT}, GitHub API on :${GITHUB_PORT}`))
