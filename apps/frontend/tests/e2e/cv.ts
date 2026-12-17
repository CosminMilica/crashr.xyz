import type { Page } from '@playwright/test';
import type { Profile } from '../../src/features/profile/api/profile.schema';
import { createCvBackend } from '../../src/test/cv-service';

/**
 * Answers `/api/cv/v1/...` in the browser context with the in-memory cv service, which reads the profile and
 * the jobs from the other in-memory services of the test. On the context: the app's mock service worker fetches
 * the requests it passes through.
 */
export async function mockCvService(page: Page, profile: object, jobs: { jobs: { id: string }[] }) {
  const backend = createCvBackend({
    profile: () => profile as Profile,
    job: id => jobs.jobs.find(job => job.id === id),
  }, { now: () => new Date() });
  await page.context().route(url => url.pathname.startsWith('/api/cv/v1/'), async (route) => {
    const request = route.request();
    const url = new URL(request.url());
    const [kind, id, rest, part] = url.pathname.replace(/^\/api\/cv\/v1\//, '').split('/') as [string, string | undefined, string | undefined, string | undefined];
    const method = request.method();
    if (kind === 'cvs' && rest === 'letter' && part === 'file') {
      const file = backend.letterFile(id ?? '', url.searchParams.get('format') ?? '', url.searchParams.get('template') ?? '', request.postDataJSON());
      await route.fulfill(file.status === 200
        ? { status: 200, body: '%PDF-letter', headers: { 'content-disposition': `attachment; filename=${(file.body as { name: string }).name}` } }
        : { status: file.status, json: file.body });
      return;
    }
    if (kind === 'interview-prep' && rest === 'file') {
      const file = backend.interviewPrepFile(id ?? '', url.searchParams.get('format') ?? '', url.searchParams.get('template') ?? '');
      await route.fulfill(file.status === 200
        ? { status: 200, body: '%PDF-interview', headers: { 'content-disposition': `attachment; filename=${(file.body as { name: string }).name}` } }
        : { status: file.status, json: file.body });
      return;
    }
    const answer = kind === 'cv-imports' ? backend.importCv(request.postDataBuffer()?.length ?? 0)
      : kind === 'jobs' && rest === 'practice' ? (method === 'POST' ? backend.startPractice(id ?? '', request.postDataJSON()) : backend.practice(id ?? '', url.searchParams.get('language'), url.searchParams.get('round')))
      : kind === 'practice' && rest === 'messages' ? backend.practiceMessages(id ?? '', url.searchParams.get('after'))
      : kind === 'practice' && rest === 'actions' ? backend.practiceAction(id ?? '', request.postDataJSON())
      : kind === 'jobs' && rest === 'interview-prep' ? (method === 'POST' ? backend.writeInterviewPrep(id ?? '', request.postDataJSON()) : backend.interviewPrep(id ?? '', url.searchParams.get('language'), url.searchParams.get('round')))
      : kind === 'interview-prep' && method === 'PUT' ? backend.editInterviewPrep(id ?? '', request.postDataJSON())
      : kind === 'stories' ? (method === 'POST' ? backend.writeStories(request.postDataJSON())
        : method === 'PUT' ? backend.editStory(id ?? '', request.postDataJSON())
          : method === 'DELETE' ? backend.deleteStory(id ?? '') : backend.stories(url.searchParams.get('language')))
      : kind === 'refused-claims' ? (method === 'POST' ? backend.refuseClaim(request.postDataJSON())
        : method === 'DELETE' ? backend.deleteRefusedClaim(id ?? '') : backend.listRefusedClaims())
      : kind === 'cvs' && rest === 'letter' ? (method === 'POST' ? backend.writeLetter(id ?? '', request.postDataJSON()) : backend.letter(id ?? ''))
      : kind === 'jobs' && rest === 'questions' ? backend.questions(id ?? '')
      : kind === 'probe' ? backend.profileProbe()
      : kind === 'jobs' && rest === 'probe' ? backend.probe(id ?? '')
      : kind === 'jobs' && rest === 'analysis' ? backend.analyze(id ?? '')
      : kind === 'cvs' && rest === 'tailored' && method === 'PUT' ? backend.edit(id ?? '', request.postDataJSON())
      : kind === 'cvs' && rest === 'profile-entries' ? backend.profileEntries(id ?? '')
      : method === 'POST' ? backend.create(request.postDataJSON())
        : method === 'DELETE' ? backend.remove(id ?? '')
          : id ? backend.get(id) : backend.list(url.searchParams.get('job_id'), url.searchParams.get('view') === 'summary');
    await route.fulfill(answer.body === undefined ? { status: answer.status, body: '' } : { status: answer.status, json: answer.body });
  });
  return backend;
}
