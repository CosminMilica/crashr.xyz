import { fileName, type DownloadedFile } from '@/features/common/download'
import { getApiClient } from '@/shared/api/client'
import { cvListSchema, cvSchema, prepQuestionsSchema, probeSchema, analysisStartSchema, letterSchema, profileEntriesSchema, interviewPrepSchema, type CvRequest, type CvTemplate, type InterviewPrepEdit, type TailoredEdit } from './cv.schema'

const BASE = '/api/cv/v1'

export const cvApi = {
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
  /** The CVs made for a job, newest first. */
  /** Every CV of the person, newest first. */
  async all() {
    return cvListSchema.parse(await getApiClient().get(`${BASE}/cvs`).json()).items
  },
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
  /** The interview prep for a job in a language; `status: none` before one is asked for. */
  async interviewPrep(jobId: string, language: 'en' | 'ro') {
    return interviewPrepSchema.parse(await getApiClient().get(`${BASE}/jobs/${encodeURIComponent(jobId)}/interview-prep`, { searchParams: { language } }).json())
  },
  /** Starts writing the interview prep; follow it with `interviewPrep`. */
  async writeInterviewPrep(jobId: string, language: 'en' | 'ro') {
    return interviewPrepSchema.parse(await getApiClient().post(`${BASE}/jobs/${encodeURIComponent(jobId)}/interview-prep`, { json: { language } }).json())
  },
  async editInterviewPrep(id: string, edit: InterviewPrepEdit) {
    return interviewPrepSchema.parse(await getApiClient().put(`${BASE}/interview-prep/${encodeURIComponent(id)}`, { json: edit }).json())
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
