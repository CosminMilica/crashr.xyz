import { t } from '@/features/common/i18n'
import type { Interview } from '../api/applications.schema'
import type { CalendarEvent } from '../calendar'
import type { TrackedJob } from '../composables/useTrackedJobs'

/** An interview as a calendar event: "Technical interview · Hootsuite", with the job and who it is with. */
export function eventOf(entry: Pick<TrackedJob, 'job'>, interview: Interview): CalendarEvent {
  const description = [entry.job.title, interview.with_whom ? t.value.applications.panel.with(interview.with_whom) : '']
    .filter(Boolean).join('\n')
  return { interview, title: `${t.value.applications.roundTitles[interview.round]} · ${entry.job.company}`, description }
}
