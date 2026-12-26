/** The days before today, out of the days of the showtimes answer. */
export const PAST_BAR_DAYS = 14

export interface SourceBarPaths {
  past: string
  upcoming: string
  /** Horizontal place of the start of today. */
  today: number
}

/** One bar per day, as tall as the busiest day of this cinema allows. */
export function adminSyncSourceBars(
  days: readonly number[],
  width: number,
  height: number,
  gap: number,
): SourceBarPaths {
  const step = width / Math.max(days.length, 1)
  const max = Math.max(...days, 1)
  let past = ''
  let upcoming = ''
  days.forEach((count, day) => {
    if (!count) return
    const tall = Math.max(2, (count / max) * (height - 1)).toFixed(1)
    const wide = (step - gap).toFixed(1)
    const bar = `M${(day * step).toFixed(1)} ${height}v-${tall}h${wide}v${tall}z`
    if (day < PAST_BAR_DAYS) past += bar
    else upcoming += bar
  })
  return { past, upcoming, today: PAST_BAR_DAYS * step }
}
