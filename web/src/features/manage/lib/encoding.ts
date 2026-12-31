import type { BatchResult } from '../../../lib/api/types.ts'
import { batches } from '../../../lib/batches.ts'

// maxBatch in internal/manage.
const MAX_BATCH = 5000

export function encodingPreview(trackIds: readonly string[]): { trackIds?: string[]; apply: boolean } {
  // An empty list would select nothing; leaving it out selects every flagged track.
  return trackIds.length > 0 ? { trackIds: [...trackIds], apply: false } : { apply: false }
}

export async function repairEncoding(
  trackIds: readonly string[],
  send: (body: { trackIds: string[]; apply: boolean }) => Promise<{ result?: BatchResult }>,
): Promise<BatchResult> {
  const total: BatchResult = { updated: [], errors: [] }
  for (const ids of batches(trackIds, MAX_BATCH)) {
    const { result } = await send({ trackIds: ids, apply: true })
    total.updated.push(...(result?.updated ?? []))
    total.errors.push(...(result?.errors ?? []))
  }
  return total
}
