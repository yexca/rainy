import { ChevronRight } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible'
import type { LibraryInfo, ScanStatus } from '@/lib/api/types'
import { formatNumber } from '@/lib/format'
import { cn } from '@/lib/utils'

/** The files (or libraries) the last scan could not index, with why; the rest of `errors` are only in the server log. */
export function ScanFailures({ status, libraries }: { status: ScanStatus; libraries: LibraryInfo[] }) {
  const { t } = useTranslation('admin')
  const [open, setOpen] = useState(false)
  const failures = status.failures
  if (failures.length === 0) return null
  const libraryName = (id: number) => libraries.find((l) => l.id === id)?.name ?? String(id)
  const showLibrary = libraries.length > 1
  const more = status.errors - failures.length

  return (
    <Collapsible open={open} onOpenChange={setOpen} className="grid gap-2">
      <CollapsibleTrigger asChild>
        <button
          type="button"
          className="-mx-2 flex min-h-11 w-fit items-center gap-1.5 rounded-lg px-2 text-sm font-medium text-destructive outline-none hover:bg-destructive/5 focus-visible:ring-[3px] focus-visible:ring-ring/50 sm:min-h-9"
        >
          <ChevronRight className={cn('size-4 transition-transform', open && 'rotate-90')} aria-hidden />
          {t('scan.failures.show')}
        </button>
      </CollapsibleTrigger>
      <CollapsibleContent>
        <ul className="grid max-h-80 divide-y overflow-y-auto rounded-lg border">
          {failures.map((f, i) => (
            <li key={`${f.libraryId}/${f.path}/${i}`} className="grid gap-0.5 px-3 py-2">
              <span className="text-sm break-all">
                {f.path ? (showLibrary ? `${libraryName(f.libraryId)} · ${f.path}` : f.path) : libraryName(f.libraryId)}
              </span>
              <span className="text-xs text-muted-foreground">{t(`scan.failures.reason.${f.reason}`, { format: f.format })}</span>
            </li>
          ))}
        </ul>
        {more > 0 ? <p className="mt-2 text-xs text-muted-foreground">{t('scan.failures.more', { count: more, formatted: formatNumber(more) })}</p> : null}
      </CollapsibleContent>
    </Collapsible>
  )
}
