export function localDay(now: Date = new Date()): string {
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-${String(now.getDate()).padStart(2, '0')}`
}

export function localMonday(now: Date = new Date()): string {
  return localDay(new Date(now.getFullYear(), now.getMonth(), now.getDate() - ((now.getDay() + 6) % 7)))
}

export function weekDays(monday: string): [Date, Date] | null {
  const [y, m, d] = monday.split('-').map(Number)
  if (!y || !m || !d) return null
  return [new Date(y, m - 1, d), new Date(y, m - 1, d + 6)]
}
