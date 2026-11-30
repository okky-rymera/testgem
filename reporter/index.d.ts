import type { Reporter } from '@playwright/test/reporter'

export interface TestgemOptions {
  /** The key of the testgem project, for example "CHK". */
  project: string
  /** The address of the testgem server. Default: the TESTGEM_URL variable. */
  url?: string
  /** The API token. Default: the TESTGEM_TOKEN variable. Do not write a token in the config file. */
  token?: string
  /** The name of a run type, for example "nightly". Default: the TESTGEM_RUN_TYPE variable. */
  runType?: string
  /** The name of the run in testgem. Default: the run type and the branch. */
  runName?: string
  /** Where the tests ran, for example "staging". Default: the TESTGEM_ENVIRONMENT variable. */
  environment?: string
  /** Send the screenshots, videos and traces of failed tests. Default: 'on-failure'. */
  attachments?: 'on-failure' | 'off'
  /** Send results when the tests do not run in CI. Default: false. */
  sendLocal?: boolean
}

declare const TestgemReporter: new (options: TestgemOptions) => Reporter
export default TestgemReporter
