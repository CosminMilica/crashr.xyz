import type { Page } from '@playwright/test';
import { createApplicationsBackend } from '../../src/test/applications-service';

/**
 * Answers `/api/applications/v1/...` in the browser context with the in-memory applications backend, which
 * outlives page reloads as the real service does. On the context: the app's mock service worker fetches
 * the requests it passes through.
 */
export async function mockApplicationsService(page: Page) {
  const backend = createApplicationsBackend();
  await page.context().route(url => url.pathname.startsWith('/api/applications/v1/'), async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace(/^\/api\/applications\/v1\//, '');
    const answer = backend.answer(request.method(), path, request.postDataJSON() as unknown);
    await route.fulfill(answer.body === undefined ? { status: answer.status, body: '' } : { status: answer.status, json: answer.body });
  });
  return backend;
}
