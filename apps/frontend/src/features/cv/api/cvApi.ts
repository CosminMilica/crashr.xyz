import { fileName, type DownloadedFile } from '@/features/common/download'
import { getApiClient } from '@/shared/api/client'
import { cvListSchema, cvSchema, cvSummaryListSchema, prepQuestionsSchema, probeSchema, analysisStartSchema, letterSchema, profileEntriesSchema, interviewPrepSchema, storyBankSchema, storySchema, refusedClaimSchema, cvImportSchema, practiceSessionSchema, practiceMessagesSchema, practiceActedSchema, type CvRequest, type CvTemplate, type InterviewPrepEdit, type StoryEdit, type TailoredEdit } from './cv.schema'
import type { Round } from '@/features/applications/api/applications.schema'
import type { ActionMessage } from '@/features/a2ui/protocol'

const BASE = '/api/cv/v1'

export const cvApi = {
  /** Reads an uploaded CV, a PDF or a DOCX, into what it says for the profile; the model can take a minute or two. */
  async importCv(file: File) {
    return cvImportSchema.parse(await getApiClient().post(`${BASE}/cv-imports`, { body: file, headers: { 'Content-Type': file.type || 'application/octet-stream' }, timeout: 240_000 }).json())
  },
  async questions(jobId: string) {
    return prepQuestionsSchema.parse(
      await getApiClient().get(`${BASE}/jobs/${encodeURIComponent(jobId)}/questions`).json(),
    )
  },
  /** The questions that make every CV stronger, asked once for the whole profile. */
  async profileProbe() {
    return probeSchema.parse(await getApiClient().get(`${BASE}/probe`).json())
  },
  /** Claude's questions for the job, asked in the background: poll while `pending`. */
  async probe(jobId: string) {
    return probeSchema.parse(await getApiClient().get(`${BASE}/jobs/${encodeURIComponent(jobId)}/probe`).json())
  },
  /** Starts Claude's reading of the job's ad in the background; its requirements replace the rules' ones. */
  async analyze(jobId: string) {
    return analysisStartSchema.parse(await getApiClient().post(`${BASE}/jobs/${encodeURIComponent(jobId)}/analysis`).json())
  },
  /** Queues a CV; it is written asynchronously (follow it with `get`). */
  async generate(body: CvRequest) {
    return cvSchema.parse(await getApiClient().post(`${BASE}/cvs`, { json: body }).json())
  },
  async get(id: string) {
    return cvSchema.parse(await getApiClient().get(`${BASE}/cvs/${encodeURIComponent(id)}`).json())
  },
  /** Every CV of the person, newest first, without what they say. */
  async summaries() {
    return cvSummaryListSchema.parse(await getApiClient().get(`${BASE}/cvs`, { searchParams: { view: 'summary' } }).json()).items
  },
  /** The CVs made for a job, newest first. */
  async forJob(jobId: string) {
    return cvListSchema.parse(await getApiClient().get(`${BASE}/cvs`, { searchParams: { job_id: jobId } }).json()).items
  },
  async letter(cvId: string) {
    return letterSchema.parse(await getApiClient().get(`${BASE}/cvs/${encodeURIComponent(cvId)}/letter`).json())
  },
  /** Starts writing the CV's cover letter and messages; follow it with `letter`. */
  async writeLetter(cvId: string, recruiter: string) {
    return letterSchema.parse(await getApiClient().post(`${BASE}/cvs/${encodeURIComponent(cvId)}/letter`, { json: { recruiter } }).json())
  },
  /** The cover letter as the person edited it, as a file with the CV's header. */
  async letterFile(cvId: string, format: 'pdf' | 'docx', template: CvTemplate, text: string): Promise<DownloadedFile> {
    const response = await getApiClient().post(`${BASE}/cvs/${encodeURIComponent(cvId)}/letter/file`, { json: { text }, searchParams: { format, template } })
    return { name: fileName(response, `Cover_Letter.${format}`), blob: await response.blob() }
  },
  /** The interview prep for a job's round in a language; `status: none` before one is asked for. */
  async interviewPrep(jobId: string, language: 'en' | 'ro', round: Round) {
    return interviewPrepSchema.parse(await getApiClient().get(`${BASE}/jobs/${encodeURIComponent(jobId)}/interview-prep`, { searchParams: { language, round } }).json())
  },
  /** Starts writing the round's prep, and the story bank first when there is none; follow it with `interviewPrep`. */
  async writeInterviewPrep(jobId: string, language: 'en' | 'ro', round: Round) {
    return interviewPrepSchema.parse(await getApiClient().post(`${BASE}/jobs/${encodeURIComponent(jobId)}/interview-prep`, { json: { language, round } }).json())
  },
  async editInterviewPrep(id: string, edit: InterviewPrepEdit) {
    return interviewPrepSchema.parse(await getApiClient().put(`${BASE}/interview-prep/${encodeURIComponent(id)}`, { json: edit }).json())
  },
  /** The latest practice session of the job's round; `status: none` before one is started. */
  async practice(jobId: string, language: 'en' | 'ro', round: Round) {
    return practiceSessionSchema.parse(await getApiClient().get(`${BASE}/jobs/${encodeURIComponent(jobId)}/practice`, { searchParams: { language, round } }).json())
  },
  /** Starts a practice session from the round's ready prep; 409 without one. */
  async startPractice(jobId: string, language: 'en' | 'ro', round: Round) {
    return practiceSessionSchema.parse(await getApiClient().post(`${BASE}/jobs/${encodeURIComponent(jobId)}/practice`, { json: { language, round } }).json())
  },
  /** The session's A2UI messages after `after`, in order. */
  async practiceMessages(id: string, after: number) {
    return practiceMessagesSchema.parse(await getApiClient().get(`${BASE}/practice/${encodeURIComponent(id)}/messages`, { searchParams: { after } }).json())
  },
  async practiceAction(id: string, message: ActionMessage) {
    return practiceActedSchema.parse(await getApiClient().post(`${BASE}/practice/${encodeURIComponent(id)}/actions`, { json: message }).json())
  },
  async stories(language: 'en' | 'ro') {
    return storyBankSchema.parse(await getApiClient().get(`${BASE}/stories`, { searchParams: { language } }).json())
  },
  /** Writes the story bank again; stories the person edited are kept. Follow it with `stories`. */
  async writeStories(language: 'en' | 'ro') {
    return storyBankSchema.parse(await getApiClient().post(`${BASE}/stories`, { json: { language } }).json())
  },
  async editStory(id: string, edit: StoryEdit) {
    return storySchema.parse(await getApiClient().put(`${BASE}/stories/${encodeURIComponent(id)}`, { json: edit }).json())
  },
  async deleteStory(id: string) {
    await getApiClient().delete(`${BASE}/stories/${encodeURIComponent(id)}`)
  },
  async refusedClaims() {
    return refusedClaimSchema.array().parse(await getApiClient().get(`${BASE}/refused-claims`).json())
  },
  /** Refuses a sentence for good; with a prep, it is also taken out of that prep's pitch and answers. */
  async refuseClaim(text: string, interviewPrepId?: string) {
    const json = interviewPrepId ? { text, interview_prep_id: interviewPrepId } : { text }
    return refusedClaimSchema.parse(await getApiClient().post(`${BASE}/refused-claims`, { json }).json())
  },
  async deleteRefusedClaim(id: string) {
    await getApiClient().delete(`${BASE}/refused-claims/${encodeURIComponent(id)}`)
  },
  async interviewPrepFile(id: string, format: 'pdf' | 'docx', template: CvTemplate): Promise<DownloadedFile> {
    const response = await getApiClient().get(`${BASE}/interview-prep/${encodeURIComponent(id)}/file`, { searchParams: { format, template } })
    return { name: fileName(response, `Interview.${format}`), blob: await response.blob() }
  },
  /** Keeps the person's own wording of a ready CV; the answer has the new ATS check. */
  async editTailored(cvId: string, edit: TailoredEdit) {
    return cvSchema.parse(await getApiClient().put(`${BASE}/cvs/${encodeURIComponent(cvId)}/tailored`, { json: edit }).json())
  },
  /** The roles, projects and education of the person's current profile, to add to the CV in the editor. */
  async profileEntries(cvId: string) {
    return profileEntriesSchema.parse(await getApiClient().get(`${BASE}/cvs/${encodeURIComponent(cvId)}/profile-entries`).json())
  },
  /** The CV as a file: the tailored version or the profile's, in a template. */
  async file(cvId: string, format: 'pdf' | 'docx', version: 'tailored' | 'profile', template: CvTemplate): Promise<DownloadedFile> {
    const response = await getApiClient().get(`${BASE}/cvs/${encodeURIComponent(cvId)}/file`, { searchParams: { format, version, template } })
    return { name: fileName(response, `CV.${format}`), blob: await response.blob() }
  },
}
