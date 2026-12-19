// Unit tests of the reporter. They need no Playwright and no testgem: a small
// local HTTP server stands in for testgem.
// Run: node --test   (in this folder)

const { test, beforeEach, afterEach } = require('node:test')
const assert = require('node:assert/strict')
const http = require('node:http')
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')

const Reporter = require('./index.js')

// The variables that the reporter reads. Each test starts with none of them,
// so that the CI system that runs these tests does not change the results.
const VARS = [
  'CI', 'TESTGEM_URL', 'TESTGEM_TOKEN', 'TESTGEM_PROJECT', 'TESTGEM_RUN_KEY', 'TESTGEM_RUN_TYPE', 'TESTGEM_RUN_NAME',
  'TESTGEM_BRANCH', 'TESTGEM_COMMIT', 'TESTGEM_ENVIRONMENT', 'TESTGEM_REPO_ROOT',
  'GITHUB_RUN_ID', 'GITHUB_RUN_ATTEMPT', 'GITHUB_HEAD_REF', 'GITHUB_REF_NAME', 'GITHUB_SHA',
  'CI_PIPELINE_ID', 'CI_COMMIT_REF_NAME', 'CI_COMMIT_SHA',
  'BUDDY_RUN_ID', 'BUDDY_EXECUTION_ID', 'BUDDY_RUN_BRANCH', 'BUDDY_EXECUTION_BRANCH', 'BUDDY_RUN_COMMIT', 'BUDDY_EXECUTION_REVISION',
  'BUILD_TAG', 'BRANCH_NAME', 'GIT_COMMIT',
]

let saved, logs, realLog, server, requests, answer, root

beforeEach(async () => {
  saved = {}
  for (const k of VARS) {
    saved[k] = process.env[k]
    delete process.env[k]
  }
  logs = []
  realLog = console.log
  console.log = (...args) => logs.push(args.join(' '))

  // The stand-in for testgem. It keeps each request and gives `answer`.
  requests = []
  answer = { status: 200, body: { run: 7, linked: 1, unlinked: 0, closed: true, results: {} } }
  server = http.createServer((req, res) => {
    const chunks = []
    req.on('data', (c) => chunks.push(c))
    req.on('end', () => {
      const raw = Buffer.concat(chunks)
      const isJSON = (req.headers['content-type'] || '').startsWith('application/json')
      requests.push({ method: req.method, url: req.url, headers: req.headers, body: isJSON ? JSON.parse(raw.toString()) : raw.toString('latin1') })
      const upload = req.url.includes('/attachments')
      res.writeHead(upload ? 201 : answer.status, { 'Content-Type': 'application/json' })
      res.end(JSON.stringify(upload ? {} : answer.body))
    })
  })
  await new Promise((done) => server.listen(0, '127.0.0.1', done))

  // A folder that stands in for the git repository with the tests.
  root = fs.mkdtempSync(path.join(os.tmpdir(), 'testgem-reporter-'))
  fs.mkdirSync(path.join(root, '.git'))
  fs.mkdirSync(path.join(root, 'e2e', 'tests'), { recursive: true })
})

afterEach(async () => {
  console.log = realLog
  for (const k of VARS) {
    if (saved[k] === undefined) delete process.env[k]
    else process.env[k] = saved[k]
  }
  await new Promise((done) => server.close(done))
  fs.rmSync(root, { recursive: true, force: true })
})

const url = () => `http://127.0.0.1:${server.address().port}`

/** A stand-in for one Playwright test, with the parts that the reporter reads. */
function fakeTest({ title = 'pays', describes = [], file = 'e2e/tests/checkout.spec.ts', line = 3, browser = 'chromium', tags = [], outcome = 'expected', results } = {}) {
  results = results || [{ retry: 0, duration: 1000, attachments: [] }]
  return {
    results,
    tags,
    location: { file: path.join(root, file), line },
    outcome: () => outcome,
    titlePath: () => ['', browser, file, ...describes, title],
  }
}

/** Runs the reporter over the tests. It gives the report that testgem got, or undefined. */
async function run(tests, { options = {}, shard = null, rootDir } = {}) {
  const reporter = new Reporter({ url: url(), token: 'tgm_test', project: 'chk', ...options })
  reporter.onBegin({ rootDir: rootDir || path.join(root, 'e2e'), shard }, { allTests: () => tests })
  await reporter.onEnd()
  const post = requests.find((r) => r.url.endsWith('/playwright'))
  return post && post.body
}

test('the reporter does not print the list of tests itself', () => {
  assert.equal(new Reporter({}).printsToStdio(), false)
})

test('on a developer machine the reporter sends nothing and prints nothing', async () => {
  const report = await run([fakeTest()])
  assert.equal(report, undefined)
  assert.equal(requests.length, 0)
  assert.deepEqual(logs, [])
})

test('in CI with a missing setting, the reporter says which one and sends nothing', async () => {
  process.env.CI = 'true'
  for (const [options, reason] of [
    [{ project: '' }, 'the "project" option is missing'],
    [{ url: '' }, 'TESTGEM_URL is not set'],
    [{ token: '' }, 'TESTGEM_TOKEN is not set'],
  ]) {
    logs.length = 0
    assert.equal(await run([fakeTest()], { options }), undefined)
    assert.deepEqual(logs, [`testgem: results are not sent: ${reason}.`])
  }
  assert.equal(requests.length, 0)
})

test('the settings can come from the environment, and "sendLocal" sends from a developer machine', async () => {
  process.env.TESTGEM_URL = url() + '///' // slashes at the end are removed
  process.env.TESTGEM_TOKEN = 'tgm_env'
  process.env.TESTGEM_PROJECT = 'chk'
  const reporter = new Reporter({ sendLocal: true })
  reporter.onBegin({ rootDir: path.join(root, 'e2e'), shard: null }, { allTests: () => [fakeTest()] })
  await reporter.onEnd()
  assert.equal(requests.length, 1)
  assert.equal(requests[0].method, 'POST')
  assert.equal(requests[0].url, '/api/projects/chk/playwright')
  assert.equal(requests[0].headers.authorization, 'Bearer tgm_env')
  assert.match(requests[0].body.run_key, /^local-\d+-[a-z0-9]+$/)
  assert.deepEqual(logs, [`testgem: 1 cases updated in ${url()}/p/CHK/runs/7`])
})

test('the report has one entry for each test, with the path from the top folder of the repository', async () => {
  process.env.CI = 'true'
  process.env.GITHUB_RUN_ID = '991'
  process.env.GITHUB_REF_NAME = 'main'
  process.env.GITHUB_SHA = 'a3f9c21d0e'
  const red = '\u001b[31m'
  const report = await run(
    [
      fakeTest({ title: 'pays with a saved card', describes: ['checkout'], tags: ['@CHK-TC1'], line: 42 }),
      fakeTest({
        title: 'refunds', browser: 'webkit', outcome: 'unexpected',
        results: [
          { retry: 0, duration: 1500.4, attachments: [], error: { message: `${red}Timeout 30000ms exceeded.\u001b[39m` } },
          { retry: 1, duration: 2000.2, attachments: [], error: { message: 'second error' } },
        ],
      }),
      fakeTest({ title: 'apple pay', outcome: 'flaky', results: [{ retry: 0, duration: 10, attachments: [], error: { message: 'first try' } }, { retry: 1, duration: 10, attachments: [] }] }),
      fakeTest({ title: 'gift card', outcome: 'skipped', results: [] }),
    ],
    { options: { runType: 'Smoke', runName: 'Nightly smoke', environment: 'staging' } },
  )
  assert.deepEqual(
    { ...report, tests: undefined },
    {
      project: 'chk', run_key: 'github-991', run_type: 'Smoke', run_name: 'Nightly smoke', branch: 'main', commit: 'a3f9c21d0e',
      environment: 'staging', shard: 1, shard_total: 1, tests: undefined,
    },
  )
  assert.deepEqual(report.tests, [
    // The title is "file › group › test". The file path starts at the folder with .git, not at the Playwright folder.
    { title: 'checkout.spec.ts › checkout › pays with a saved card', file: 'e2e/tests/checkout.spec.ts', line: 42, tags: ['@CHK-TC1'], browser: 'chromium', status: 'passed', duration_ms: 1000, error: '', retries: 0 },
    // The duration is the sum of all tries. The error is the first one, without color codes.
    { title: 'checkout.spec.ts › refunds', file: 'e2e/tests/checkout.spec.ts', line: 3, tags: [], browser: 'webkit', status: 'failed', duration_ms: 3501, error: 'Timeout 30000ms exceeded.', retries: 1 },
    { title: 'checkout.spec.ts › apple pay', file: 'e2e/tests/checkout.spec.ts', line: 3, tags: [], browser: 'chromium', status: 'flaky', duration_ms: 20, error: 'first try', retries: 1 },
    { title: 'checkout.spec.ts › gift card', file: 'e2e/tests/checkout.spec.ts', line: 3, tags: [], browser: 'chromium', status: 'skipped', duration_ms: 0, error: '', retries: 0 },
  ])
  // The local paths of the screenshots are not part of the report.
  assert.ok(!('files' in report.tests[0]))
})

test('a long error is cut at 8,000 characters, and a thrown value that is not an Error is used too', async () => {
  process.env.CI = 'true'
  const report = await run([
    fakeTest({ title: 'long', outcome: 'unexpected', results: [{ retry: 0, duration: 1, attachments: [], error: { message: 'x'.repeat(9000) } }] }),
    fakeTest({ title: 'value', outcome: 'unexpected', results: [{ retry: 0, duration: 1, attachments: [], error: { value: 'a thrown string' } }] }),
    fakeTest({ title: 'no error text', outcome: 'unexpected', results: [{ retry: 0, duration: 1, attachments: [] }] }),
  ])
  assert.equal(report.tests[0].error.length, 8000)
  assert.equal(report.tests[1].error, 'a thrown string')
  assert.equal(report.tests[2].error, '')
})

test('TESTGEM_REPO_ROOT sets the folder that the file paths start from', async () => {
  process.env.CI = 'true'
  process.env.TESTGEM_REPO_ROOT = path.join(root, 'e2e')
  const report = await run([fakeTest()])
  assert.equal(report.tests[0].file, 'tests/checkout.spec.ts')
})

test('the run key is the same for all shards of one CI job, for each known CI system', async () => {
  process.env.CI = 'true'
  for (const [vars, want] of [
    [{ GITHUB_RUN_ID: '991' }, 'github-991'],
    // A job that runs again on GitHub ("Re-run failed jobs") keeps its key.
    // Only the failed shards report again, so a new run would wait for the
    // other shards for ever. testgem replaces the old results in the same run.
    [{ GITHUB_RUN_ID: '991', GITHUB_RUN_ATTEMPT: '1' }, 'github-991'],
    [{ GITHUB_RUN_ID: '991', GITHUB_RUN_ATTEMPT: '2' }, 'github-991'],
    [{ CI_PIPELINE_ID: '500' }, 'gitlab-500'],
    [{ BUDDY_RUN_ID: '12' }, 'buddy-12'],
    [{ BUDDY_EXECUTION_ID: '13' }, 'buddy-13'],
    [{ BUILD_TAG: 'jenkins-shop-45' }, 'jenkins-jenkins-shop-45'],
    // The own key wins over the CI system.
    [{ GITHUB_RUN_ID: '991', TESTGEM_RUN_KEY: 'my-key' }, 'my-key'],
  ]) {
    Object.assign(process.env, vars)
    requests.length = 0
    const report = await run([fakeTest()], { shard: { current: 2, total: 4 } })
    assert.equal(report.run_key, want)
    assert.equal(report.shard, 2)
    assert.equal(report.shard_total, 4)
    for (const k of Object.keys(vars)) delete process.env[k]
  }
})

test('the branch and the commit come from the CI system, and the own variables win', async () => {
  process.env.CI = 'true'
  for (const [vars, branch, commit] of [
    [{ GITHUB_REF_NAME: 'main', GITHUB_SHA: 'aaa' }, 'main', 'aaa'],
    // For a pull request, GitHub gives the branch of the pull request in GITHUB_HEAD_REF.
    [{ GITHUB_HEAD_REF: 'feature', GITHUB_REF_NAME: '12/merge', GITHUB_SHA: 'aaa' }, 'feature', 'aaa'],
    [{ CI_COMMIT_REF_NAME: 'gitlab-branch', CI_COMMIT_SHA: 'bbb' }, 'gitlab-branch', 'bbb'],
    [{ BUDDY_RUN_BRANCH: 'buddy-branch', BUDDY_RUN_COMMIT: 'ccc' }, 'buddy-branch', 'ccc'],
    [{ BUDDY_EXECUTION_BRANCH: 'old-buddy', BUDDY_EXECUTION_REVISION: 'ddd' }, 'old-buddy', 'ddd'],
    [{ BRANCH_NAME: 'jenkins-branch', GIT_COMMIT: 'eee' }, 'jenkins-branch', 'eee'],
    [{ GITHUB_REF_NAME: 'main', GITHUB_SHA: 'aaa', TESTGEM_BRANCH: 'mine', TESTGEM_COMMIT: 'fff' }, 'mine', 'fff'],
    [{}, '', ''],
  ]) {
    Object.assign(process.env, vars)
    requests.length = 0
    const report = await run([fakeTest()])
    assert.equal(report.branch, branch)
    assert.equal(report.commit, commit)
    for (const k of Object.keys(vars)) delete process.env[k]
  }
})

test('with shards on a CI system that is not known, each shard is its own run and the reporter says how to fix it', async () => {
  process.env.CI = 'true'
  const report = await run([fakeTest()], { shard: { current: 2, total: 4 } })
  assert.match(report.run_key, /^local-/)
  assert.equal(report.shard, 1)
  assert.equal(report.shard_total, 1)
  assert.match(logs[0], /Set TESTGEM_RUN_KEY/)
})

test('the last line says how many tests link no case, and where testgem says why', async () => {
  process.env.CI = 'true'
  answer.body = { run: 9, linked: 3, unlinked: 2, results: {} }
  await run([fakeTest()])
  assert.deepEqual(logs, [`testgem: 3 cases updated in ${url()}/p/CHK/runs/9 · 2 tests link no case, see why in ${url()}/p/CHK/automation`])
})

test('when testgem saved the report but could not answer with the run, the reporter says so and sends no files', async () => {
  process.env.CI = 'true'
  answer.body = { saved: true, message: 'The change is saved, but testgem cannot give its answer now.' }
  await run([failedWithFile(['@CHK-TC1'])])
  assert.deepEqual(logs, ['testgem: the results are saved, but testgem did not answer with the run. The files of failed tests were not added.'])
  assert.equal(requests.length, 1) // the report only: no file, and no second send
})

test('when testgem refuses the report, the reporter prints the reason and does not throw', async () => {
  process.env.CI = 'true'
  answer = { status: 401, body: { error: 'This token is not valid.' } }
  await run([fakeTest()])
  assert.deepEqual(logs, ['testgem: the results were not saved (401): This token is not valid.'])
})

test('when testgem is not there, the reporter prints one line and does not throw', async () => {
  process.env.CI = 'true'
  const reporter = new Reporter({ url: 'http://127.0.0.1:1', token: 't', project: 'chk' })
  reporter.onBegin({ rootDir: root, shard: null }, { allTests: () => [fakeTest()] })
  await reporter.onEnd() // must not throw: the test run keeps its own exit code
  assert.equal(logs.length, 1)
  assert.match(logs[0], /^testgem: the results were not sent: /)
})

test('an http:// address of another machine gets a warning, because the token crosses the network with no encryption', async () => {
  for (const [address, warn] of [
    ['http://tests.acme.dev', true],
    ['http://10.0.0.12:8787', true],
    ['http://localhost.acme.dev', true],
    ['https://tests.acme.dev', false],
    ['http://localhost:8787', false],
    ['http://LOCALHOST:8787', false],
    ['http://testgem.localhost', false],
    ['http://127.0.0.1:8787', false],
    ['http://[::1]:8787', false],
    ['not an address', false], // the send gives the error
  ]) {
    assert.equal(Reporter.plainHTTP(address), warn, address)
  }

  // The warning is one line before the send. The reporter still sends, and it does not throw.
  process.env.CI = 'true'
  const reporter = new Reporter({ url: 'http://testgem.invalid/', token: 't', project: 'chk' })
  reporter.onBegin({ rootDir: root, shard: null }, { allTests: () => [fakeTest()] })
  await reporter.onEnd()
  assert.equal(logs.length, 2)
  assert.equal(logs[0], 'testgem: http://testgem.invalid is a plain HTTP address. The API token and the results cross the network with no encryption. Use the https:// address of testgem.')
  assert.match(logs[1], /^testgem: the results were not sent: /)
})

/** A failed test with one screenshot on disk. */
function failedWithFile(tags, { name = 'screenshot', fileName = 'test-failed-1.png', title = 'pays' } = {}) {
  const file = path.join(root, fileName)
  fs.writeFileSync(file, 'PNG-DATA')
  return fakeTest({
    title, tags, outcome: 'unexpected',
    results: [{ retry: 0, duration: 1, error: { message: 'boom' }, attachments: [
      { name, path: file, contentType: 'image/png' },
      { name: 'gone', path: path.join(root, 'not-there.png'), contentType: 'image/png' }, // Playwright removed it
      { name: 'in memory', body: Buffer.from('x'), contentType: 'text/plain' }, // no file on disk
    ] }],
  })
}

test('the files of a failed test go to the result of its case, or of its data row', async () => {
  process.env.CI = 'true'
  answer.body = { run: 7, linked: 2, unlinked: 0, results: { 1: 11, '1-1': 11, '1-2': 12, 5: 50, 6: 60, '6-1': 60, '6-3': 63 } }
  await run([
    failedWithFile(['@CHK-TC1-2'], { fileName: 'a.png' }), // the data row with the number 2 of CHK-TC1
    failedWithFile(['@chk-tc5-9'], { fileName: 'b.png', title: 'row that is not there' }), // CHK-TC5 has no row 9: no result, no file
    failedWithFile(['@WEB-TC1'], { fileName: 'c.png', title: 'other project' }), // the tag of another project
    failedWithFile(['@CHK-TC77'], { fileName: 'd.png', title: 'no such case' }), // testgem gave no result for it
    failedWithFile([], { fileName: 'e.png', title: 'tag in the title @chk-tc5' }), // any letter case
    failedWithFile(['@CHK-TC6', '@CHK-TC6-3'], { fileName: 'f.png', title: 'both tags' }), // the row tag wins: row 3 only, not row 1
    failedWithFile(['@CHK-1', '@CHK-TC1:2'], { fileName: 'g.png', title: 'old forms' }), // testgem gives the old forms no result
  ])
  const uploads = requests.filter((r) => r.url.includes('/attachments'))
  assert.deepEqual(uploads.map((r) => r.url), [
    '/api/projects/CHK/runs/7/results/12/attachments',
    '/api/projects/CHK/runs/7/results/50/attachments',
    '/api/projects/CHK/runs/7/results/63/attachments',
  ])
  for (const up of uploads) {
    assert.equal(up.headers.authorization, 'Bearer tgm_test')
    assert.match(up.headers['content-type'], /^multipart\/form-data/)
    assert.ok(up.body.includes('PNG-DATA'))
    // The file gets the name that the test gave it, with the extension of the file.
    assert.ok(up.body.includes('filename="screenshot.png"'))
  }
  assert.equal(logs.at(-2), 'testgem: 3 files of failed tests added (screenshots, videos, traces)')
})

test('a file keeps its own name when the test gave none, and a name with the extension stays as it is', async () => {
  process.env.CI = 'true'
  answer.body = { run: 7, linked: 1, unlinked: 0, results: { 1: 11 } }
  await run([failedWithFile(['@CHK-TC1'], { name: '', fileName: 'generated-name.png' }), failedWithFile(['@CHK-TC1'], { name: 'trace.png', fileName: 'x.png', title: 'second' })])
  const bodies = requests.filter((r) => r.url.includes('/attachments')).map((r) => r.body)
  assert.ok(bodies[0].includes('filename="generated-name.png"'))
  assert.ok(bodies[1].includes('filename="trace.png"'))
  assert.equal(logs.at(-2), 'testgem: 2 files of failed tests added (screenshots, videos, traces)')
})

test('the files of a passed test are not sent, and "attachments: off" sends no files', async () => {
  process.env.CI = 'true'
  answer.body = { run: 7, linked: 1, unlinked: 0, results: { 1: 11 } }
  const passed = failedWithFile(['@CHK-TC1'])
  passed.outcome = () => 'expected'
  await run([passed])
  assert.equal(requests.filter((r) => r.url.includes('/attachments')).length, 0)

  requests.length = 0
  await run([failedWithFile(['@CHK-TC1'])], { options: { attachments: 'off' } })
  assert.equal(requests.length, 1) // the report only
})

test('after a key change, the files of a test with the tag of the new key or the old key still go up', async () => {
  process.env.CI = 'true'
  // The project was CHK and is NEW now; the setting still says "chk". testgem names both keys.
  answer.body = { run: 7, linked: 2, unlinked: 0, keys: ['NEW', 'CHK'], results: { 4: 40, 5: 50 } }
  await run([
    failedWithFile(['@NEW-TC4'], { fileName: 'a.png' }), // the new key
    failedWithFile(['@chk-tc5'], { fileName: 'b.png', title: 'old key' }), // the old key
    failedWithFile(['@WEB-TC4'], { fileName: 'c.png', title: 'other project' }),
  ])
  assert.deepEqual(requests.filter((r) => r.url.includes('/attachments')).map((r) => r.url), [
    '/api/projects/CHK/runs/7/results/40/attachments',
    '/api/projects/CHK/runs/7/results/50/attachments',
  ])
})

test('a project key of 16 characters works in a tag', async () => {
  process.env.CI = 'true'
  answer.body = { run: 7, linked: 2, unlinked: 0, keys: ['WCVBOOKINGSYSTEM'], results: { 4: 40, '5-2': 52 } }
  await run([
    failedWithFile(['@WCVBOOKINGSYSTEM-TC4'], { fileName: 'a.png' }),
    failedWithFile(['@wcvbookingsystem-tc5-2'], { fileName: 'b.png', title: 'row 2' }),
  ])
  assert.deepEqual(requests.filter((r) => r.url.includes('/attachments')).map((r) => r.url), [
    '/api/projects/CHK/runs/7/results/40/attachments',
    '/api/projects/CHK/runs/7/results/52/attachments',
  ])
})

test('an email address in a title or a tag is not the tag of a case', async () => {
  process.env.CI = 'true'
  answer.body = { run: 7, linked: 1, unlinked: 0, results: { 3: 30 } }
  await run([
    failedWithFile([], { fileName: 'a.png', title: 'signs in as qa@chk-tc3.test' }),
    failedWithFile([], { fileName: 'b.png', title: 'signs in as QA@CHK-TC3' }),
    failedWithFile([], { fileName: 'c.png', title: 'pays (@CHK-TC3)' }), // a bracket before the "@" is fine
  ])
  assert.deepEqual(requests.filter((r) => r.url.includes('/attachments')).map((r) => r.url), [
    '/api/projects/CHK/runs/7/results/30/attachments',
  ])
})
