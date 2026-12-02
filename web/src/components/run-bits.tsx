import type { RunCounts, RunSummary } from '@/api/types'
import { cn } from '@/lib/utils'
import { resultColor, resultName } from '@/lib/helpers'

import { Pill } from './case-bits'

/** The word of a run: "Passed" when its pass rule is met, else "Failed". */
export function RunStatus({ run }: { run: Pick<RunSummary, 'status' | 'rule_met'> }) {
  if (run.status === 'open') return <Pill className="bg-blue-soft text-blue-dark">In progress</Pill>
  return run.rule_met ? (
    <Pill className="bg-green-soft text-green" title="The pass rule of the run is met">
      Passed
    </Pill>
  ) : (
    <Pill className="bg-red-soft text-red" title="The pass rule of the run is not met">
      Failed
    </Pill>
  )
}

export function ResultBar({ counts, className }: { counts: RunCounts; className?: string }) {
  const parts = (['passed', 'failed', 'blocked', 'skipped', 'untested'] as const).filter((k) => counts[k] > 0)
  const label = parts.map((k) => `${counts[k]} ${resultName[k].toLowerCase()}`).join(', ')
  return (
    <span role="img" aria-label={label || 'No cases'} title={label} className={cn('flex h-1.5 overflow-hidden rounded-full bg-track', className)}>
      {parts.map((k) => (
        <span key={k} className={resultColor[k]} style={{ width: `${(counts[k] / counts.total) * 100}%` }} />
      ))}
    </span>
  )
}

