// @testgem/playwright: sends the results of a Playwright run to testgem.
//
// The reporter never fails the test run. When testgem does not answer, it
// prints one line and the tests keep their own exit code.

const fs = require('node:fs')
const path = require('node:path')

const env = process.env

/**
 * The same value for all shards of one CI job, so they go in one testgem run.
 *
 * The key has no attempt number (GITHUB_RUN_ATTEMPT). "Re-run failed jobs"
 * starts only the shards that failed. With a new key they would start a new
 * testgem run that waits for the other shards and never closes. With the same
 * key, testgem replaces the old results of these tests and judges the run again.
 */
function runKey() {
  if (env.TESTGEM_RUN_KEY) return env.TESTGEM_RUN_KEY
  if (env.GITHUB_RUN_ID) return `github-${env.GITHUB_RUN_ID}`
  if (env.CI_PIPELINE_ID) return `gitlab-${env.CI_PIPELINE_ID}`
  if (env.BUDDY_RUN_ID || env.BUDDY_EXECUTION_ID) return `buddy-${env.BUDDY_RUN_ID || env.BUDDY_EXECUTION_ID}`
  if (env.BUILD_TAG) return `jenkins-${env.BUILD_TAG}`
  return `local-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`
}

function branch() {
  return (
    env.TESTGEM_BRANCH ||
    env.GITHUB_HEAD_REF ||
    env.GITHUB_REF_NAME ||
    env.CI_COMMIT_REF_NAME ||
    env.BUDDY_RUN_BRANCH ||
    env.BUDDY_EXECUTION_BRANCH ||
    env.BRANCH_NAME ||
    ''
  )
}

function commit() {
  return env.TESTGEM_COMMIT || env.GITHUB_SHA || env.CI_COMMIT_SHA || env.BUDDY_RUN_COMMIT || env.BUDDY_EXECUTION_REVISION || env.GIT_COMMIT || ''
}

/**
 * The top folder of the git repository that holds `dir`. testgem reads the
 * test files from the repository, so it needs their paths from that folder,
 * also when Playwright runs in a subfolder such as e2e/.
 */
function repoRoot(dir) {
  for (let d = path.resolve(dir); ; d = path.dirname(d)) {
    if (fs.existsSync(path.join(d, '.git'))) return d
    if (d === path.dirname(d)) return process.cwd()
  }
}

/**
 * True when `url` is an http:// address of another machine. Then the API
 * token and the results cross the network with no encryption. An address of
 * this machine (localhost, 127.0.0.1, [::1]) is not a risk.
 */
function plainHTTP(url) {
  let u
  try {
    u = new URL(url)
  } catch {
    return false // fetch gives the error for an address that is not valid
  }
  if (u.protocol !== 'http:') return false
  const host = u.hostname.toLowerCase().replace(/\.$/, '')
  return !(host === 'localhost' || host.endsWith('.localhost') || /^127(\.\d{1,3}){3}$/.test(host) || host === '[::1]')
}

const stripColors = (s) => s.replace(/\u001b\[[0-9;]*m/g, '')

class TestgemReporter {
  constructor(options = {}) {
    this.options = options
    this.url = (options.url || env.TESTGEM_URL || '').replace(/\/+$/, '')
    this.token = options.token || env.TESTGEM_TOKEN || ''
    this.project = options.project || env.TESTGEM_PROJECT || ''
    this.off = ''
    if (!env.CI && !options.sendLocal && !env.TESTGEM_RUN_KEY) this.off = 'not in CI (set sendLocal: true to send from your machine)'
    else if (!this.project) this.off = 'the "project" option is missing'
    else if (!this.url) this.off = 'TESTGEM_URL is not set'
    else if (!this.token) this.off = 'TESTGEM_TOKEN is not set'
  }

  printsToStdio() {
    return false
  }

  onBegin(config, suite) {
    this.config = config
    this.suite = suite
  }

  async onEnd() {
    if (this.off) {
      if (env.CI) console.log(`testgem: results are not sent: ${this.off}.`)
      return
    }
    const root = env.TESTGEM_REPO_ROOT ? path.resolve(env.TESTGEM_REPO_ROOT) : repoRoot(this.config.rootDir)
    const tests = this.suite.allTests().map((test) => {
      const last = test.results[test.results.length - 1]
      const outcome = test.outcome() // expected | unexpected | flaky | skipped
      const status = outcome === 'flaky' ? 'flaky' : outcome === 'skipped' ? 'skipped' : outcome === 'expected' ? 'passed' : 'failed'
      // titlePath: ['', project, file, ...describes, test]
      const [, browser, , ...names] = test.titlePath()
      // Path from the top folder of the repository, with forward slashes.
      const file = path.relative(root, test.location.file).split(path.sep).join('/')
      const failed = test.results.find((r) => r.error)
      // Files that Playwright made for a failed test: screenshot, video, trace.
      const files = status === 'failed' ? test.results.flatMap((r) => r.attachments).filter((a) => a.path && fs.existsSync(a.path)) : []
      return {
        files,
        title: `${path.basename(file)} › ${names.join(' › ')}`,
        file,
        line: test.location.line,
        tags: test.tags || [],
        browser: browser || '',
        status,
        duration_ms: Math.round(test.results.reduce((ms, r) => ms + r.duration, 0)),
        // testgem keeps 8,000 characters of an error. Do not send more.
        error: status === 'passed' ? '' : stripColors(String((failed && failed.error && (failed.error.message || failed.error.value)) || '')).slice(0, 8000),
        retries: last ? last.retry : 0,
      }
    })
    let shard = this.config.shard
    const runKeyNow = runKey()
    if (shard && shard.total > 1 && runKeyNow.startsWith('local-')) {
      // testgem cannot tell that the shards are one CI job, so each shard becomes its own run.
      console.log('testgem: this CI is not known, so each shard makes its own run. Set TESTGEM_RUN_KEY to the ID of the CI job in all shards to get one run.')
      shard = null
    }
    const report = {
      project: this.project,
      run_key: runKeyNow,
      run_type: this.options.runType || env.TESTGEM_RUN_TYPE || '',
      run_name: this.options.runName || env.TESTGEM_RUN_NAME || '',
      branch: branch(),
      commit: commit(),
      environment: this.options.environment || env.TESTGEM_ENVIRONMENT || '',
      shard: shard ? shard.current : 1,
      shard_total: shard ? shard.total : 1,
      tests: tests.map(({ files, ...t }) => t),
    }
    if (plainHTTP(this.url)) {
      console.log(`testgem: ${this.url} is a plain HTTP address. The API token and the results cross the network with no encryption. Use the https:// address of testgem.`)
    }
    try {
      const res = await fetch(`${this.url}/api/projects/${encodeURIComponent(this.project)}/playwright`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${this.token}` },
        body: JSON.stringify(report),
        signal: AbortSignal.timeout(60_000),
      })
      const body = await res.json().catch(() => ({}))
      if (!res.ok) {
        console.log(`testgem: the results were not saved (${res.status}): ${body.error || res.statusText}`)
        return
      }
      if (body.saved && body.run === undefined) {
        // testgem saved the results, but could not give the run and the results (a rare error after the save).
        // Without them the reporter cannot add the files. A second send of the report is not needed.
        console.log('testgem: the results are saved, but testgem did not answer with the run. The files of failed tests were not added.')
        return
      }
      const key = this.project.toUpperCase()
      if (this.options.attachments !== 'off') await this.sendFiles(tests, body, key)
      console.log(
        `testgem: ${body.linked} cases updated in ${this.url}/p/${key}/runs/${body.run}` +
          // A test links no case when it has no tag, a tag in an old form, or a tag of a row that the case does not have.
          // The Automation page of testgem gives the reason of each.
          (body.unlinked ? ` · ${body.unlinked} tests link no case, see why in ${this.url}/p/${key}/automation` : ''),
      )
    } catch (err) {
      console.log(`testgem: the results were not sent: ${err.message}`)
    }
  }
}

/**
 * The cases that the tags and the title of a test name: "128" for "@CHK-TC128", "128-2" for "@CHK-TC128-2" (the data row
 * with the number 2). The letter case does not count, and a tag with an old key of the project works too, as in testgem.
 * A row tag wins over the tag of the whole case: a test with "@CHK-TC128" and "@CHK-TC128-2" is for row 2. The old forms
 * "@CHK-128" and "@CHK-TC128:2" name nothing: testgem gives them no result. A letter, a digit or "_" just before or after
 * the tag makes it part of another word, such as the email address qa@chk-tc2.test, so it is no tag.
 */
function casesOf(test, keys) {
  const whole = new Set()
  const rows = new Set()
  for (const text of [...test.tags, test.title]) {
    for (const m of text.matchAll(/(?<![A-Z0-9_])@([A-Z][A-Z0-9]{1,15})-(TC)?(\d+)(?:([-:])(\d+))?/gi)) {
      if (/[A-Z0-9_]/i.test(text[m.index + m[0].length] || '')) continue
      if (!keys.includes(m[1].toUpperCase())) continue
      if (!m[2] || m[4] === ':') continue // an old form
      const n = String(Number(m[3]))
      if (m[5] && Number(m[5]) > 0) rows.add(`${n}-${Number(m[5])}`)
      else whole.add(n)
    }
  }
  const withRow = new Set([...rows].map((r) => r.split('-')[0]))
  return [...[...whole].filter((n) => !withRow.has(n)), ...rows]
}

/** Adds the files of the failed tests to their results in testgem. 100 MB for each file is the limit. */
TestgemReporter.prototype.sendFiles = async function (tests, receipt, key) {
  let sent = 0
  // testgem says which keys the project has: a tag with an old key counts too, and the option can hold an old key.
  const keys = Array.isArray(receipt.keys) && receipt.keys.length ? receipt.keys.map((k) => String(k).toUpperCase()) : [key]
  for (const test of tests) {
    for (const n of casesOf(test, keys)) {
      // The result of the data row, or of the case for a tag with no row. A row that the case does not have gets no result.
      const result = receipt.results && receipt.results[n]
      if (!result) continue
      for (const file of test.files) {
        try {
          if (fs.statSync(file.path).size > 100 * 1024 * 1024) continue
          const form = new FormData()
          // Playwright stores the file under a long generated name. Use the name that the test gave it.
          const ext = path.extname(file.path)
          const name = file.name ? (file.name.endsWith(ext) ? file.name : file.name + ext) : path.basename(file.path)
          form.append('file', new Blob([fs.readFileSync(file.path)], { type: file.contentType }), name)
          const res = await fetch(`${this.url}/api/projects/${key}/runs/${receipt.run}/results/${result}/attachments`, {
            method: 'POST',
            headers: { Authorization: `Bearer ${this.token}` },
            body: form,
            signal: AbortSignal.timeout(120_000),
          })
          if (res.ok) sent++
        } catch {
          // A file that does not go through must not stop the other files.
        }
      }
    }
  }
  if (sent > 0) console.log(`testgem: ${sent} ${sent === 1 ? 'file' : 'files'} of failed tests added (screenshots, videos, traces)`)
}

module.exports = TestgemReporter
module.exports.default = TestgemReporter
module.exports.plainHTTP = plainHTTP
