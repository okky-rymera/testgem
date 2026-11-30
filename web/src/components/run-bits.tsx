import type { RunCounts, RunSummary } from '@/api/types'
import { cn } from '@/lib/utils'
import { resultColor, resultName } from '@/lib/helpers'

import { Pill } from './case-bits'

export function RunStatus({ run }: { run: Pick<RunSummary, 'status' | 'rule_met'> }) {
  if (run.status === 'open') return <Pill className="bg-blue-soft text-blue-dark">In progress</Pill>
  return run.rule_met ? (
    <Pill className="bg-green-soft text-green">Rule met</Pill>
  ) : (
    <Pill className="bg-red-soft text-red">Rule not met</Pill>
  )
}

export function ResultBar({ counts, className }: { counts: RunCounts; className?: string }) {
  const parts = (['passed', 'failed', 'blocked', 'skipped', 'untested'] as const).filter((k) => counts[k] > 0)
  const label = parts.map((k) => `${counts[k]} ${resultName[k].toLowerCase()}`).join(', ')
  return (
    <span role="img" aria-label={label || 'No cases'} title={label} className={cn('flex h-1.5 overflow-hidden rounded-full bg-[#E2E1DA]', className)}>
      {parts.map((k) => (
        <span key={k} className={resultColor[k]} style={{ width: `${(counts[k] / counts.total) * 100}%` }} />
      ))}
    </span>
  )
}

