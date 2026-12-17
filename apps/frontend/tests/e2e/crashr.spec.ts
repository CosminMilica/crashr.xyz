import { expect, test } from '@playwright/test';
import { saveCoverage } from './coverage';
import { mockApplicationsService } from './applications';
import { mockCvService } from './cv';
import { mockJobsService } from './jobs';
import { mockProfileService, sampleProfile } from './profile';
import { mockSession } from './session';
import { seedId } from '../../src/test/jobs-seed';

test.beforeEach(async ({ page }) => mockSession(page));
test.afterEach(async ({ page }, testInfo) => saveCoverage(page, testInfo));

test('a new person picks Romanian and their fields, then finds jobs in them', async ({ page }) => {
  const errors: string[] = [];
  page.on('pageerror', error => errors.push(error.message));
  const profile = await mockProfileService(page, { ...sampleProfile(), app_language: '', domains: [] });
  await mockJobsService(page);
  await mockApplicationsService(page);
  await page.goto('/jobs');
  await expect(page).toHaveURL(/\/welcome\?to=(%2F|\/)jobs$/);
  await expect(page.getByRole('heading', { name: 'Welcome to crashr' })).toBeVisible();
  await page.getByRole('radio', { name: /Română/ }).click();
  await expect(page.getByRole('heading', { name: 'Bine ai venit în crashr' })).toBeVisible();
  await expect(page.locator('html')).toHaveAttribute('lang', 'ro');
  await page.getByRole('button', { name: 'Continuă' }).click();
  await page.locator('[data-test="domain-it"]').click();
  await page.locator('[data-test="domain-accounting"]').click();
  await expect(page.getByText('2 domenii alese')).toBeVisible();
  await page.getByRole('button', { name: 'Gata, arată-mi joburile' }).click();
  await expect(page).toHaveURL(/\/jobs$/);
  await expect(page.getByRole('heading', { name: 'Caută joburi' })).toBeVisible();
  await page.getByRole('button', { name: 'Contabilitate' }).click();
  await expect(page.getByText('Filtre pentru Contabilitate')).toBeVisible();
  await expect(page.getByRole('navigation', { name: 'Principal' }).getByRole('link', { name: /Salvate/ })).toBeVisible();
  expect(profile.app_language).toBe('ro');
  expect(profile.domains).toEqual(['it', 'accounting']);
  expect(errors).toEqual([]);
});

for (const language of ['en', 'ro'] as const) {
  test(`Find jobs ranks by fit, suggests a skip under the bar and keeps a job anyway (${language})`, async ({ page }) => {
    const words = {
      en: { atLeast: '3+', any: 'Any fit', newest: 'Newest', best: 'Best fit', skip: 'Suggested: skip', keep: 'Keep anyway', kept: 'Kept anyway', undo: 'Undo', bar: 'My bar (4.0+)' },
      ro: { atLeast: '3+', any: 'Orice potrivire', newest: 'Cele mai noi', best: 'Cea mai bună potrivire', skip: 'Sugestie: sari peste', keep: 'Păstrează oricum', kept: 'Păstrat oricum', undo: 'Anulează', bar: 'Pragul meu (4,0+)' },
    }[language];
    const errors: string[] = [];
    page.on('pageerror', error => errors.push(error.message));
    await mockProfileService(page, { ...sampleProfile(), app_language: language });
    await mockJobsService(page);
    const applications = await mockApplicationsService(page);
    await page.goto('/jobs');
    const tiles = page.locator('[data-test="job-tile"]');
    await expect(tiles.first()).toBeVisible();
    const fits = async () => (await tiles.locator('[data-test="fit"]').allTextContents()).map(text => Number.parseFloat(text.replace('~', '').replace(',', '.')));
    const all = await fits();
    expect(all).toEqual([...all].sort((a, b) => b - a));
    const under = all.filter(fit => fit < 4).length;
    expect(under).toBeGreaterThan(0);
    await expect(page.locator('[data-test="skip-badge"]')).toHaveCount(under);
    await expect(page.locator('[data-test="skip-badge"]').first()).toHaveText(words.skip);
    await expect(tiles.first().locator('[data-test="fit-reasons"]')).not.toBeEmpty();

    await page.getByRole('button', { name: words.newest, exact: true }).click();
    await expect(page.getByRole('button', { name: words.newest, exact: true })).toHaveAttribute('aria-pressed', 'true');
    await page.getByRole('button', { name: words.best, exact: true }).click();
    await page.getByRole('button', { name: words.atLeast, exact: true }).click();
    await expect(tiles).toHaveCount(all.filter(fit => fit >= 3).length);
    await page.getByRole('button', { name: words.bar, exact: true }).click();
    await expect(tiles).toHaveCount(all.length - under);
    await page.getByRole('button', { name: words.any, exact: true }).click();
    await expect(tiles).toHaveCount(all.length);

    const flagged = tiles.filter({ has: page.locator('[data-test="skip-badge"]') }).first();
    const name = await flagged.getAttribute('aria-label');
    await flagged.getByRole('button', { name: words.keep }).click();
    const kept = tiles.filter({ has: page.getByText(words.kept) });
    await expect(kept).toHaveAttribute('aria-label', name!);
    await expect(page.locator('[data-test="skip-badge"]')).toHaveCount(under - 1);
    await expect.poll(() => applications.fitOverrides.size).toBe(1);
    await page.getByRole('button', { name: words.bar, exact: true }).click();
    await expect(tiles).toHaveCount(all.length - under + 1);
    await page.reload();
    await expect(page.locator('[data-test="skip-badge"]')).toHaveCount(under - 1);
    await kept.getByRole('button', { name: words.undo, exact: true }).click();
    await expect.poll(() => applications.fitOverrides.size).toBe(0);
    await expect(page.locator('[data-test="skip-badge"]')).toHaveCount(under);
    expect(errors).toEqual([]);
  });
}

test('a phone opens the profile summary and edits the details with the tab bar at hand', async ({ page }) => {
  const errors: string[] = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.setViewportSize({ width: 360, height: 780 });
  const profile = await mockProfileService(page);
  await mockJobsService(page);
  await mockApplicationsService(page);
  await page.goto('/');
  await expect(page.getByText('Ready to tailor')).toBeVisible();
  await expect(page.getByRole('heading', { level: 1, name: 'Andrei Popescu' })).toBeVisible();
  await expect(page.locator('[data-test="avatar"]')).toHaveText('AP');
  await expect(page.getByText('Next up: add a GitHub or LinkedIn link')).toHaveCount(0);
  await expect(page.getByRole('heading', { name: 'Your job search, day by day' })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360);
  await page.getByRole('link', { name: 'Edit my details' }).click();
  await expect(page.getByRole('heading', { level: 1, name: 'My details' })).toBeVisible();
  await page.getByRole('button', { name: /^Skills/ }).click();
  await page.getByLabel('Add a skill').fill('Terraform');
  await page.getByRole('button', { name: 'Add', exact: true }).click();
  await expect(page.getByRole('button', { name: 'Remove Terraform' })).toBeVisible();
  await expect.poll(() => profile.skills).toContain('Terraform');
  await page.getByRole('button', { name: /Contact data/ }).click();
  await page.getByLabel('GitHub').fill('');
  await page.getByLabel('GitHub').blur();
  await expect(page.getByText('Next up: add a GitHub or LinkedIn link')).toBeVisible();
  const scrollWidth = await page.evaluate(() => document.documentElement.scrollWidth);
  expect(scrollWidth).toBeLessThanOrEqual(360);
  await expect(page.locator('[data-shell="tabs"]')).toBeVisible();
  expect(errors).toEqual([]);
});

test('from Find jobs to a tailored CV for an added job, marked as applied', async ({ page }) => {
  const errors: string[] = [];
  page.on('pageerror', error => errors.push(error.message));
  const profile = await mockProfileService(page);
  const jobs = await mockJobsService(page);
  await mockCvService(page, profile, jobs);
  await mockApplicationsService(page);
  await page.goto('/jobs');
  await expect(page.getByRole('heading', { name: 'Find jobs' })).toBeVisible();
  await expect(page.locator('[data-test="job-tile"]').first()).toBeVisible();
  await page.getByRole('link', { name: 'Add a job' }).click();
  await page.getByLabel('Link to the job ad').fill('https://careers.northwind.example/jobs/platform-engineer');
  await page.getByRole('button', { name: 'Read the job' }).click();
  await expect(page.getByText('Check what we found')).toBeVisible();
  await page.getByRole('button', { name: 'Save and prepare my CV' }).click();
  await expect(page.getByRole('heading', { name: 'Prepare your CV' })).toBeVisible();
  await expect(page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: /Saved/ })).toContainText('1 saved');

  await page.getByLabel('Your experience with Kubernetes').fill('Ran a Kubernetes cluster with 30 services');
  await page.locator('[data-test="gap"]').filter({ hasText: 'Kubernetes' }).getByRole('button', { name: 'Add to my CV' }).click();
  // The job is hybrid in another city and the person does not relocate: the match stays capped, and says why.
  await expect(page.locator('[data-test="match"]')).toHaveText('40%');
  await expect(page.locator('[data-test="match-note"]')).toContainText(['You live in Iași and are not open to relocation.']);
  await expect.poll(() => profile.experience[0]!.notes?.at(-1)).toEqual({ text: 'Ran a Kubernetes cluster with 30 services', skills: ['Kubernetes'] });
  await page.getByRole('button', { name: 'Generate CV · 40% match' }).click();
  await expect(page.getByRole('heading', { name: 'Tailoring your CV' })).toBeVisible();
  await expect(page.getByRole('heading', { name: 'Your CV is ready' })).toBeVisible({ timeout: 10_000 });
  await expect(page.getByRole('button', { name: 'Tailored' })).toHaveAttribute('aria-pressed', 'true');
  await expect(page.getByText('ATS check')).toBeVisible();
  await expect(page.locator('[data-test="cv-name"]')).toHaveText('Andrei Popescu');
  await expect(page.getByText('Andrei_Popescu_CV_Northwind_Cloud.pdf')).toBeVisible();
  await expect(page.getByRole('article', { name: 'CV preview' })).toContainText('DevOps engineer who automates infrastructure and keeps services running.');
  await page.getByLabel("Recruiter's name (optional)").fill('Ana Pop');
  await page.getByRole('button', { name: 'Write them' }).click();
  await expect(page.getByRole('textbox', { name: 'Cover letter' })).toHaveValue(/^Dear Ana Pop,/);
  await page.getByRole('button', { name: 'LinkedIn note' }).click();
  await expect(page.getByRole('textbox', { name: 'LinkedIn note' })).toHaveValue(/^Hi Ana, I applied for the Platform Engineer role/);
  await page.getByRole('link', { name: 'Edit the text' }).click();
  await expect(page.getByRole('heading', { name: 'Edit your CV' })).toBeVisible();
  // A tall window keeps both handles on screen for the drag.
  await page.setViewportSize({ width: 1280, height: 1600 });
  await page.getByRole('button', { name: 'Move Experience', exact: true }).dragTo(page.getByRole('button', { name: 'Move Summary', exact: true }));
  await expect(page.locator('[data-test="sections"] > [data-sortable-item] h2').first()).toHaveText('Experience');
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Your CV is ready' })).toBeVisible();
  await expect(page.getByRole('article', { name: 'CV preview' }).locator('h2').first()).toHaveText('Experience');
  await page.getByRole('button', { name: 'I applied to this job' }).click();
  await expect(page.getByRole('button', { name: 'Marked as applied ✓' })).toBeVisible();

  await page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: /Applications/ }).click();
  await page.getByRole('tab', { name: /^All applications/ }).click();
  await expect(page.locator('[data-test="stage-applied"]').getByRole('heading', { name: 'Platform Engineer' })).toBeVisible();
  expect(errors).toEqual([]);
});

test('a role and an education entry are edited in place', async ({ page }) => {
  const errors: string[] = [];
  page.on('pageerror', error => errors.push(error.message));
  const profile = await mockProfileService(page);
  await mockJobsService(page);
  await mockApplicationsService(page);
  await page.goto('/profile/details');
  await page.getByRole('button', { name: /^Experience/ }).click();
  await page.getByRole('button', { name: 'Edit DevOps Engineer' }).click();
  const roleForm = page.getByRole('form', { name: 'Edit DevOps Engineer' });
  await expect(roleForm.getByLabel('Company', { exact: true })).toHaveValue('Verde Cloud');
  await roleForm.getByLabel('Role', { exact: true }).fill('Platform Engineer');
  await roleForm.getByRole('button', { name: '+ Add a highlight' }).click();
  await roleForm.getByLabel('Highlight 4', { exact: true }).fill('Cut cloud costs by 30%');
  await roleForm.getByRole('button', { name: 'Save' }).click();
  await expect(roleForm).toHaveCount(0);
  await expect(page.getByText('Cut cloud costs by 30%')).toBeVisible();
  expect(profile.experience[0]).toMatchObject({ id: 'r1', role: 'Platform Engineer' });

  await page.getByRole('button', { name: /Education/ }).click();
  await page.getByRole('button', { name: 'Edit BSc Computer Science' }).click();
  const educationForm = page.getByRole('form', { name: 'Edit BSc Computer Science' });
  await expect(educationForm.getByLabel('School', { exact: true })).toHaveValue('University of Iași');
  await educationForm.getByLabel('Degree title', { exact: true }).fill('BSc Informatics');
  await educationForm.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByText('BSc Informatics')).toBeVisible();
  expect(profile.education[0]).toMatchObject({ id: 'e1', degree: 'BSc Informatics' });
  expect(errors).toEqual([]);
});

test('work preferences, a project and a certification are saved from the profile', async ({ page }) => {
  const errors: string[] = [];
  page.on('pageerror', error => errors.push(error.message));
  const profile = await mockProfileService(page);
  await mockJobsService(page);
  await mockApplicationsService(page);
  await page.goto('/profile/details');
  await page.getByRole('button', { name: /Work preferences/ }).click();
  await page.getByRole('button', { name: 'Remote', exact: true }).click();
  await expect(page.getByRole('button', { name: 'Remote', exact: true })).toHaveAttribute('aria-pressed', 'true');
  await page.getByLabel('Available from', { exact: true }).fill('2027-02');
  await page.getByLabel('Available from', { exact: true }).blur();
  await expect.poll(() => profile.available_from).toBe('2027-02');
  expect(profile.work_modes).toEqual(['hybrid', 'remote']);

  await page.getByRole('button', { name: /Projects/ }).click();
  await page.getByRole('button', { name: '+ Add a project' }).click();
  const projectForm = page.getByRole('form', { name: 'Add a project' });
  await projectForm.getByLabel('Project name', { exact: true }).fill('Home lab');
  await projectForm.getByLabel('Highlight 1', { exact: true }).fill('Ran 12 containers on one host');
  await projectForm.getByLabel('Result of highlight 1', { exact: true }).fill('kept uptime above 99.9%');
  await projectForm.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByText('kept uptime above 99.9%')).toBeVisible();

  await page.getByRole('button', { name: /Certifications/ }).click();
  await page.getByRole('button', { name: '+ Add a certification' }).click();
  const certificationForm = page.getByRole('form', { name: 'Add a certification' });
  await certificationForm.getByLabel('Certification', { exact: true }).fill('Terraform Associate');
  await certificationForm.getByLabel('Issued', { exact: true }).fill('2025-04');
  await certificationForm.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByText('issued 04/2025')).toBeVisible();
  expect(profile.certifications[0]).toMatchObject({ name: 'Terraform Associate', issued: '2025-04' });
  expect(errors).toEqual([]);
});

test('a CV upload fills the profile with what is ticked', async ({ page }) => {
  const errors: string[] = [];
  page.on('pageerror', error => errors.push(error.message));
  const profile = await mockProfileService(page);
  const jobs = await mockJobsService(page);
  await mockApplicationsService(page);
  const cvs = await mockCvService(page, profile, jobs);
  await page.goto('/profile/details');
  await page.locator('[data-test="cv-import-file"]').setInputFiles({ name: 'cv.pdf', mimeType: 'application/pdf', buffer: Buffer.from('%PDF-1.4 a CV') });
  const dialog = page.getByRole('dialog', { name: 'Import from your CV' });
  await expect(dialog.getByText('Now: DevOps Engineer')).toBeVisible();
  await dialog.getByRole('checkbox', { name: 'Terraform' }).click();
  await dialog.getByRole('button', { name: 'Add 6 to my profile' }).click();
  await expect(page.getByText('Added 6 things to your profile.', { exact: true })).toBeVisible();
  await expect.poll(() => profile.skills.includes('Kubernetes')).toBe(true);
  expect(profile.skills).not.toContain('Terraform');
  expect(profile.headline).toBe('DevOps Engineer');
  expect(cvs.imports).toHaveLength(1);
  await expect(page.getByText('1 project', { exact: true })).toBeVisible();
  expect(errors).toEqual([]);
});

test('a job read from pasted text after its link needed a login, then prepared', async ({ page }) => {
  const errors: string[] = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.setViewportSize({ width: 390, height: 860 });
  const profile = await mockProfileService(page);
  const jobs = await mockJobsService(page);
  await mockCvService(page, profile, jobs);
  await mockApplicationsService(page);
  await page.goto('/saved');
  await page.getByRole('link', { name: 'Add a job', exact: true }).first().click();
  await expect(page.locator('[data-shell="tabs"]').getByRole('link', { name: /Saved/ })).toHaveAttribute('aria-current', 'page');
  await page.getByLabel('Link to the job ad').fill('https://www.linkedin.com/jobs/view/42');
  await page.getByRole('button', { name: 'Read the job' }).click();
  await expect(page.getByText('LinkedIn shows job pages only to signed-in members')).toBeVisible();
  await page.getByRole('button', { name: 'Paste the text instead' }).click();
  await expect(page.getByLabel('Link to the ad (optional, to find it again)')).toHaveValue('https://www.linkedin.com/jobs/view/42');
  await page.getByLabel('The job ad').fill([
    'DevOps Engineer', 'Firma: Carpathia Systems, Brașov (hibrid)', 'Responsabilități', '- Administrezi servere Linux și containere Docker.',
    '- Automatizezi infrastructura cu Terraform.', 'Cerințe', '- Minimum 3 ani experiență în DevOps.',
  ].join('\n'));
  await page.getByRole('button', { name: 'Read the job' }).click();
  await expect(page.getByText('Read from the text you pasted')).toBeVisible();
  await expect(page.getByRole('note')).toContainText('Based in Brașov, hybrid. You live in Iași');
  await page.getByRole('button', { name: 'Save and prepare my CV' }).click();
  await expect(page.getByRole('heading', { name: 'Prepare your CV' })).toBeVisible();
  await expect(page.getByText(/^DevOps Engineer ·/)).toBeVisible();
  expect(jobs.jobs[0]).toMatchObject({ source: 'text', url: 'https://www.linkedin.com/jobs/view/42', added_by_me: true });
  expect(errors).toEqual([]);
});

test('a saved job is still in Saved after a reload', async ({ page }) => {
  const errors: string[] = [];
  page.on('pageerror', error => errors.push(error.message));
  await mockProfileService(page);
  await mockJobsService(page);
  const applications = await mockApplicationsService(page);
  await page.goto('/jobs/add?from=saved');
  await page.getByLabel('Link to the job ad').fill('https://careers.northwind.example/jobs/platform-engineer');
  await page.getByRole('button', { name: 'Read the job' }).click();
  await page.getByRole('button', { name: 'Save to my jobs' }).click();
  const table = page.getByRole('table', { name: 'Saved jobs' });
  await expect(table.getByRole('link', { name: 'Platform Engineer' })).toBeVisible();
  await page.reload();
  await expect(table.getByRole('link', { name: 'Platform Engineer' })).toBeVisible();
  await expect(table.getByRole('columnheader', { name: 'Must-haves' })).toBeVisible();
  await expect(page.locator('[data-test="since"]')).toHaveText(/^\d{1,2} [A-Z][a-z]{2}$/);
  expect([...applications.applications.values()].map(item => item.status)).toEqual(['saved']);
  await page.getByRole('button', { name: 'Your profile and menu' }).click();
  await page.getByRole('menuitem', { name: 'Skill gaps' }).click();
  await expect(page.getByRole('heading', { name: 'Skill gaps' })).toBeVisible();
  await expect(page.getByRole('link', { name: /^Platform Engineer/ }).first()).toBeVisible();
  expect(errors).toEqual([]);
});

test('the Send to crashr bookmark brings a LinkedIn job to Add a job in one click', async ({ page }) => {
  const errors: string[] = [];
  page.on('pageerror', error => errors.push(error.message));
  await mockProfileService(page);
  await mockJobsService(page);
  await mockApplicationsService(page);
  await page.goto('/jobs/add');
  const href = await page.locator('[data-test="send-to-crashr"] a').getAttribute('href');
  expect(href).toMatch(/^javascript:/);

  // LinkedIn opens in its own tab, so this page stays on crashr for the coverage saved after each test.
  const linkedin = 'https://www.linkedin.com/jobs/view/42/';
  const site = await page.context().newPage();
  await site.route(linkedin, route => route.fulfill({ contentType: 'text/html', body: [
    '<html><head><title>DevOps Engineer | spektr | LinkedIn</title></head><body><main>',
    '<h1 class="job-details-jobs-unified-top-card__job-title">DevOps Engineer</h1>',
    '<div class="job-details-jobs-unified-top-card__company-name">spektr</div>',
    '<div id="job-details">About the job<br>We run Kubernetes on AWS for a compliance platform.<br>Requirements<br>',
    '- Kubernetes<br>- Terraform<br>- 3 years of DevOps work in a product team.</div>',
    '</main></body></html>',
  ].join('') }));
  await site.goto(linkedin);
  const opened = site.waitForEvent('popup');
  await site.evaluate(code => new Function(code)(), decodeURIComponent(href!.slice('javascript:'.length)));
  const app = await opened;
  app.on('pageerror', error => errors.push(error.message));
  await expect(app.getByText('Read from the text you pasted')).toBeVisible();
  await expect(app.getByLabel('Job title', { exact: true })).toHaveValue('DevOps Engineer');
  await expect(app.getByLabel('Company', { exact: true })).toHaveValue('spektr');
  expect(new URL(app.url()).hash).toBe('');
  expect(errors).toEqual([]);
});

test('a phone reads the market for its position and opens what to learn', async ({ page }) => {
  const errors: string[] = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.setViewportSize({ width: 390, height: 844 });
  await mockProfileService(page);
  const jobs = await mockJobsService(page);
  jobs.trend.push(...Array.from({ length: 8 }, (_, index) => ({ day: `2026-11-${20 + index}`, open: 3 + (index % 2), new: 1, closed: 0 })));
  await mockApplicationsService(page);
  await page.goto('/trends');
  await expect(page.getByRole('heading', { name: 'Market trends' })).toBeVisible();
  await expect(page.getByRole('heading', { name: 'Roles in DevOps' })).toBeVisible();
  await expect(page.getByText('You have 5 of the top 10')).toBeVisible();
  await expect(page.locator('[data-test="open-panel"] path').first()).toBeVisible();
  await expect(page.locator('[data-test="new-panel"] [data-test="bar"]').first()).toBeVisible();
  await expect(page.getByRole('heading', { name: 'Level and location' })).toBeVisible();
  const bar = await page.locator('[data-test="skill"] svg rect').nth(1).boundingBox();
  expect(bar!.width).toBeGreaterThan(0);
  await page.getByRole('link', { name: 'See the roadmap' }).click();
  await expect(page).toHaveURL(/\/learn\?area=DevOps/);
  await expect(page.locator('[data-test="roadmap"]')).toBeVisible();
  await page.locator('[data-test="roadmap-node"]').first().click();
  await expect(page.locator('[data-test="roadmap-card"]')).toBeVisible();
  await expect(page.locator('[data-test="roadmap-card"] a').first()).toHaveAttribute('href', /^https:\/\//);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.getByRole('link', { name: 'Market trends' }).first().click();
  await expect(page.getByRole('heading', { name: 'Roles in DevOps' })).toBeVisible();
  const scrollWidth = await page.evaluate(() => document.documentElement.scrollWidth);
  expect(scrollWidth).toBeLessThanOrEqual(390);
  expect(errors).toEqual([]);
});

test('an application goes from applied to an interview, a note and a close', async ({ page }) => {
  const errors: string[] = [];
  page.on('pageerror', error => errors.push(error.message));
  await mockProfileService(page);
  const jobs = await mockJobsService(page);
  const applications = await mockApplicationsService(page);
  const job = jobs.jobs.find(item => item.id === seedId(3))!;
  applications.track(seedId(3), 'cv_ready', 'applied');
  await page.goto('/applications');
  await page.getByRole('tab', { name: /^All applications/ }).click();
  const applied = page.locator('[data-test="stage-applied"]');
  await expect(applied.getByRole('heading', { name: job.title })).toBeVisible();

  // A follow-up is due, so the row's button is I followed up and They contacted me is in its menu.
  await expect(applied.getByRole('button', { name: 'I followed up' })).toBeVisible();
  await applied.getByRole('button', { name: 'More actions' }).click();
  await page.getByRole('menuitem', { name: 'They contacted me' }).click();
  const dialog = page.getByRole('dialog', { name: 'They contacted you' });
  await dialog.getByRole('button', { name: 'Email' }).click();
  await dialog.getByLabel('Note (optional)').fill('Recruiter asked for a technical round');
  await dialog.getByRole('button', { name: 'Save' }).click();

  const panel = page.locator('[data-test="application-panel"]');
  const form = panel.locator('[data-test="interview-form"]');
  await form.getByRole('button', { name: 'Technical' }).click();
  await form.getByLabel('Date').fill(new Date(Date.now() + 3 * 86_400_000).toISOString().slice(0, 10));
  await form.getByLabel('Time').fill('14:00');
  await form.getByLabel('Link or address').fill('https://meet.example/abc');
  await form.getByRole('button', { name: 'Save interview' }).click();
  await expect(panel.locator('[data-test="interview"]')).toContainText('Technical interview');
  await expect(panel.locator('[data-test="interview"]').getByRole('link', { name: 'Open link' })).toHaveAttribute('href', 'https://meet.example/abc');
  await panel.getByLabel('Notes on this application').fill('Ask about on-call');
  await page.getByRole('dialog', { name: job.title }).getByRole('button', { name: 'Close', exact: true }).click();

  await page.getByRole('tab', { name: /^Up next/ }).click();
  await expect(page.locator('[data-test="up-next"]')).toContainText(`Technical interview · ${job.company}`);
  await page.getByRole('tab', { name: /^All applications/ }).click();
  await expect(page).toHaveURL(/\/applications\?view=board$/);
  const inTalks = page.locator('[data-test="stage-in_talks"]');
  await expect(inTalks.locator('[data-test="next-interview"]')).toContainText('Technical interview · Video');
  await expect.poll(() => applications.applications.get(seedId(3))).toMatchObject({ status: 'interview', contact_channel: 'email', note: 'Ask about on-call' });

  await inTalks.getByRole('button', { name: 'More actions' }).click();
  await page.getByRole('menuitem', { name: 'Close application' }).hover();
  await page.getByRole('menuitem', { name: 'Rejected' }).click();
  await page.locator('[data-test="filter-closed"]').click();
  await expect(page).toHaveURL(/\/applications\?view=board&stage=closed$/);
  await expect(page.locator('[data-test="stage-closed"]').getByRole('heading', { name: job.title })).toBeVisible();
  await expect.poll(() => applications.applications.get(seedId(3))).toMatchObject({ status: 'closed', outcome: 'rejected' });
  await page.getByRole('tab', { name: /^Up next/ }).click();
  await expect(page.locator('[data-test="up-next"]')).toHaveCount(0);
  await expect(page.locator('[data-test="up-next-empty"]')).toBeVisible();
  expect(errors).toEqual([]);
});

for (const language of ['en', 'ro'] as const) {
  test(`an application three weeks old asks for a follow-up, which is recorded and counted in the stats (${language})`, async ({ page }) => {
    const words = {
      en: { due: 'Follow-up due 8 days ago.', followedUp: 'I followed up', dialog: 'You followed up', note: 'Note (optional)', save: 'Save', history: 'Followed up · LinkedIn', close: 'Close', stats: 'Stats', title: 'Application stats', applied: 'Applied 1', followed: 'Followed up Yes Too few to tell', board: /^All applications/ },
      ro: { due: 'Trebuia să revii acum 8 zile.', followedUp: 'Am revenit', dialog: 'Ai revenit', note: 'Notă (opțional)', save: 'Salvează', history: 'Ai revenit · LinkedIn', close: 'Închide', stats: 'Statistici', title: 'Statistici aplicări', applied: 'Aplicate 1', followed: 'Ai revenit Da Prea puține ca să spunem', board: /^Toate aplicările/ },
    }[language];
    const errors: string[] = [];
    page.on('pageerror', error => errors.push(error.message));
    await mockProfileService(page, { ...sampleProfile(), app_language: language });
    const jobs = await mockJobsService(page);
    const applications = await mockApplicationsService(page);
    const job = jobs.jobs.find(item => item.id === seedId(3))!;
    applications.track(seedId(3), 'cv_ready', 'applied');
    applications.applications.get(seedId(3))!.applied_at = new Date(Date.now() - 22 * 86_400_000).toISOString();
    await page.goto('/applications');

    await expect(page.locator('[data-test="up-next-follow-up"]')).toContainText(job.company);
    await page.getByRole('tab', { name: words.board }).click();
    const card = page.locator('[data-test="stage-applied"] [data-test="follow-up"]');
    await expect(card).toContainText(words.due);
    await page.locator('[data-test="stage-applied"]').getByRole('button', { name: words.followedUp }).click();
    const dialog = page.getByRole('dialog', { name: words.dialog });
    await dialog.getByRole('button', { name: 'LinkedIn' }).click();
    await dialog.getByLabel(words.note).fill('Asked for an update');
    await dialog.getByRole('button', { name: words.save }).click();
    await expect.poll(() => applications.followUps.get(seedId(3))?.map(item => [item.channel, item.note])).toEqual([['linkedin', 'Asked for an update']]);
    await expect(card).toHaveCount(0);

    await page.locator('[data-test="stage-applied"]').getByRole('button', { name: job.title }).click();
    await expect(page.locator('[data-test="history"]')).toContainText(words.history);
    await page.getByRole('dialog', { name: job.title }).getByRole('button', { name: words.close, exact: true }).click();

    await page.getByRole('link', { name: words.stats }).click();
    await expect(page).toHaveURL(/\/applications\/stats$/);
    await expect(page.getByRole('heading', { name: words.title })).toBeVisible();
    await expect(page.locator('[data-test="funnel-applied"]')).toHaveText(new RegExp(words.applied.replace(' ', '\\s*')));
    await expect(page.locator('[data-test="group-followed_up"]')).toHaveText(new RegExp(words.followed.split(' ').join('\\s*')));
    expect(errors).toEqual([]);
  });
}

for (const language of ['en', 'ro'] as const) {
  test(`an applied job gets an interview prep per round, with a sentence refused, a missing fact answered, the HR card, edits and a download (${language})`, async ({ page }) => {
    const words = {
      en: {
        prepare: 'Prepare for the interview', rounds: 'Interview round', technical: 'Technical', hr: 'HR', write: 'Write my interview prep', questions: 'Likely questions',
        checklist: 'Technical checklist', story: 'Story: Built and maintained', point: 'As DevOps Engineer at Verde Cloud, this is work I do every week.', refuse: 'I can\'t defend this: ',
        production: 'broke in production', save: 'Save to my profile', saved: 'Saved to DevOps Engineer at Verde Cloud', edit: 'Edit', question: 'Question 1', done: 'Save',
        notice: 'Your notice period is 4 weeks.', salary: 'Ask for the role\'s salary band first.', pitch: 'I work as DevOps Engineer at Verde Cloud.', pdf: 'Download the interview prep as PDF',
      },
      ro: {
        prepare: 'Pregătește-te de interviu', rounds: 'Etapa interviului', technical: 'Tehnic', hr: 'HR', write: 'Scrie pregătirea pentru interviu', questions: 'Întrebări probabile',
        checklist: 'Listă tehnică', story: 'Poveste: Built and maintained', point: 'Ca DevOps Engineer la Verde Cloud, fac asta în fiecare săptămână.', refuse: 'Nu pot susține asta: ',
        production: 'stricat în producție', save: 'Salvează în profil', saved: 'Salvat la DevOps Engineer la Verde Cloud', edit: 'Editează', question: 'Întrebarea 1', done: 'Salvează',
        notice: 'Preavizul tău e de 4 săptămâni.', salary: 'Întreabă mai întâi de bugetul rolului.', pitch: 'Lucrez ca DevOps Engineer la Verde Cloud.', pdf: 'Descarcă pregătirea pentru interviu ca PDF',
      },
    }[language];
    const errors: string[] = [];
    page.on('pageerror', error => errors.push(error.message));
    const profile = await mockProfileService(page, { ...sampleProfile(), app_language: language });
    const jobs = await mockJobsService(page);
    const applications = await mockApplicationsService(page);
    const cv = await mockCvService(page, profile, jobs);
    const job = jobs.jobs.find(item => item.id === seedId(3))!;
    applications.track(seedId(3), 'cv_ready', 'applied');
    await page.goto('/applications?view=board');
    await page.locator('[data-test="stage-applied"]').getByRole('button', { name: job.title }).click();
    await page.getByRole('link', { name: words.prepare }).click();
    await expect(page).toHaveURL(new RegExp(`/jobs/${seedId(3)}/interview$`));

    const rounds = page.getByRole('tablist', { name: words.rounds });
    await expect(rounds.getByRole('tab', { name: words.technical })).toHaveAttribute('aria-selected', 'true');
    await expect(page.getByRole('heading', { name: words.checklist })).toBeVisible();
    await page.getByRole('button', { name: words.write }).click();
    await expect(page.getByRole('heading', { name: words.questions })).toBeVisible();
    const first = page.locator('[data-test="interview-question"]').first();
    await expect(first.locator('[data-test="question-story"]')).toContainText(words.story);
    await expect(first).toContainText(words.point);

    await first.getByRole('button', { name: `${words.refuse}${words.point}` }).click();
    await expect(page.locator('[data-test="interview-questions"]')).not.toContainText(words.point);
    expect(cv.refusedClaims.map(claim => claim.text)).toEqual([words.point]);

    const missing = page.locator('[data-test="missing-fact"]').filter({ hasText: words.production });
    await missing.locator('textarea').fill('Restored the billing database from backup after a failed migration.');
    await missing.getByRole('button', { name: words.save }).click();
    await expect(missing.locator('[data-test="missing-saved"]')).toContainText(words.saved);
    await expect.poll(() => ((profile.experience[0] as { notes?: { text: string }[] }).notes ?? []).map(note => note.text)).toContain('Restored the billing database from backup after a failed migration.');

    await page.getByRole('button', { name: words.edit, exact: true }).click();
    await page.getByLabel(words.question, { exact: true }).fill('Why this role, and why now?');
    await page.getByRole('button', { name: words.done, exact: true }).click();
    await expect(page.locator('[data-test="interview-question"]').first()).toContainText('Why this role, and why now?');
    expect(cv.preps.get(`${seedId(3)}:${language}:technical`)!.prep.edited_at).not.toBeNull();

    const download = page.waitForEvent('download');
    await page.getByRole('button', { name: words.pdf }).click();
    expect((await download).suggestedFilename()).toMatch(/Interview\.pdf$/);

    await rounds.getByRole('tab', { name: words.hr, exact: true }).click();
    const card = page.locator('[data-test="hr-card"]');
    await expect(card.locator('[data-test="hr-notice"]')).toContainText(words.notice);
    await expect(card.locator('[data-test="hr-salary"]')).toContainText(words.salary);
    await page.getByRole('button', { name: words.write }).click();
    await expect(card.locator('[data-test="interview-pitch"]')).toContainText(words.pitch);
    expect(cv.preps.has(`${seedId(3)}:${language}:hr`)).toBe(true);
    expect(errors).toEqual([]);
  });

  test(`the story bank is written once, edited in the person's words and reached from the interview prep (${language})`, async ({ page }) => {
    const words = {
      en: { bank: 'Your story bank', write: 'Write my stories', edit: 'Edit Built and maintained deployment pipelines for internal services.', title: 'Title', save: 'Save', edited: 'Edited by you', learned: 'What I learned' },
      ro: { bank: 'Banca ta de povești', write: 'Scrie-mi poveștile', edit: 'Editează Built and maintained deployment pipelines for internal services.', title: 'Titlu', save: 'Salvează', edited: 'Editată de tine', learned: 'Ce am învățat' },
    }[language];
    const errors: string[] = [];
    page.on('pageerror', error => errors.push(error.message));
    const profile = await mockProfileService(page, { ...sampleProfile(), app_language: language });
    const jobs = await mockJobsService(page);
    await mockApplicationsService(page);
    const cv = await mockCvService(page, profile, jobs);
    await page.goto(`/jobs/${seedId(3)}/interview`);
    await page.getByRole('link', { name: words.bank }).click();
    await expect(page).toHaveURL(/\/stories$/);
    await expect(page.getByRole('heading', { name: words.bank, level: 1 })).toBeVisible();

    await page.getByRole('button', { name: words.write }).click();
    const story = page.locator('[data-test="story"]').first();
    await expect(story).toContainText(words.learned);
    await story.getByRole('button', { name: words.edit }).click();
    await story.getByLabel(words.title).fill('The pipeline rebuild');
    await story.getByRole('button', { name: words.save, exact: true }).click();
    await expect(story).toContainText('The pipeline rebuild');
    await expect(story).toContainText(words.edited);
    expect(cv.banks.get(language)!.bank.stories[0]!.title).toBe('The pipeline rebuild');
    expect(errors).toEqual([]);
  });

  test(`a mock interview from the round's prep: an answer gets feedback from the profile's facts, then the next question and the summary (${language})`, async ({ page }) => {
    const words = {
      en: { practice: 'Practice this round', title: 'Practice interview', start: 'Start practice', first: 'Question 1 of', second: 'Question 2 of', answer: 'Your answer', send: 'Send my answer', strong: 'Strong', stronger: 'As DevOps Engineer at Verde Cloud, I own this work.', next: 'Next question', finish: 'Finish', summary: 'How it went', skipped: 'Skipped' },
      ro: { practice: 'Exersează această etapă', title: 'Exersează interviul', start: 'Începe exercițiul', first: 'Întrebarea 1 din', second: 'Întrebarea 2 din', answer: 'Răspunsul tău', send: 'Trimite răspunsul', strong: 'Puternic', stronger: 'Ca DevOps Engineer la Verde Cloud, mă ocup de asta.', next: 'Următoarea întrebare', finish: 'Termină', summary: 'Cum a mers', skipped: 'Sărită' },
    }[language];
    const errors: string[] = [];
    page.on('pageerror', error => errors.push(error.message));
    const profile = await mockProfileService(page, { ...sampleProfile(), app_language: language });
    const jobs = await mockJobsService(page);
    await mockApplicationsService(page);
    const cv = await mockCvService(page, profile, jobs);
    cv.writeInterviewPrep(seedId(3), { language, round: 'technical' });
    await page.goto(`/jobs/${seedId(3)}/interview`);
    await page.getByRole('link', { name: words.practice }).click();
    await expect(page).toHaveURL(new RegExp(`/jobs/${seedId(3)}/practice\\?round=technical$`));
    await expect(page.getByRole('heading', { name: words.title, level: 1 })).toBeVisible();

    await page.getByRole('button', { name: words.start }).click();
    const question = page.locator('[data-test="practice-question"]');
    await expect(question).toContainText(words.first);
    await expect(page.getByRole('button', { name: words.send })).toBeDisabled();
    await page.getByLabel(words.answer, { exact: true }).fill('I rebuilt the deployment pipeline and cut release time, then wrote down the steps so the team could repeat them without me. It took two quarters and saves hours every week.');
    await page.getByRole('button', { name: words.send }).click();
    await expect(page.locator('[data-test="practice-verdict"]')).toContainText(words.strong);
    await expect(page.locator('[data-test="practice-stronger"]')).toContainText(words.stronger);

    await page.getByRole('button', { name: words.next }).click();
    await expect(question).toContainText(words.second);
    await page.getByRole('button', { name: words.finish }).click();
    const summary = page.locator('[data-test="practice-summary"]');
    await expect(summary).toContainText(words.summary);
    await expect(summary.locator('[data-test="practice-summary-item"]').first()).toContainText(words.strong);
    await expect(summary.locator('[data-test="practice-summary-item"]').nth(1)).toContainText(words.skipped);
    expect(cv.practices[0]!.session).toMatchObject({ language, round: 'technical', status: 'done' });
    expect(errors).toEqual([]);
  });
}

for (const language of ['en', 'ro'] as const) {
  test(`several pasted links are read in the background, one per row, and one of them is saved (${language})`, async ({ page }) => {
    const words = {
      en: { tab: 'Several links', field: 'Job links', found: '5 links found', read: 'Read 5 links', reading: 'Reading your links', done: 'Your links',
        summary: '5 of 5 read · 2 added · 1 already in crashr · 2 not read', exists: 'Already in crashr', login: 'LinkedIn shows job pages only to signed-in members',
        save: 'Save Platform Engineer', saved: 'Saved', paste: 'Paste the ad', text: 'Text', link: 'Link to the ad (optional, to find it again)' },
      ro: { tab: 'Mai multe linkuri', field: 'Linkurile joburilor', found: '5 linkuri găsite', read: 'Citește 5 linkuri', reading: 'Citim linkurile', done: 'Linkurile tale',
        summary: '5 din 5 citite · 2 adăugate · 1 era deja în crashr · 2 necitite', exists: 'Deja în crashr', login: 'LinkedIn arată anunțurile doar membrilor autentificați',
        save: 'Salvează Platform Engineer', saved: 'Salvat', paste: 'Lipește anunțul', text: 'Text', link: 'Linkul anunțului (opțional, ca să-l regăsești)' },
    }[language];
    const errors: string[] = [];
    page.on('pageerror', error => errors.push(error.message));
    const profile = await mockProfileService(page, { ...sampleProfile(), app_language: language });
    const jobs = await mockJobsService(page);
    const cv = await mockCvService(page, profile, jobs);
    const applications = await mockApplicationsService(page);
    await page.goto('/jobs/add');
    await page.getByRole('tab', { name: words.tab }).click();
    await page.getByLabel(words.field).fill([
      'From the newsletter: https://careers.northwind.example/jobs/platform-engineer.',
      'https://careers.northwind.example/jobs/site-reliability',
      'https://www.linkedin.com/jobs/view/4300000001',
      'https://www.linkedin.com/jobs/view/99',
      'https://down.example.org/jobs/x',
    ].join('\n'));
    await expect(page.locator('[data-test="links-found"]')).toHaveText(words.found);
    await page.getByRole('button', { name: words.read }).click();
    await expect(page.getByRole('heading', { name: words.reading, exact: true })).toBeVisible();
    await expect(page.locator('[data-test="batch-link"]')).toHaveCount(5);
    await expect(page.getByRole('heading', { name: words.done, exact: true })).toBeVisible({ timeout: 15_000 });
    await expect(page.locator('[data-test="batch-progress"]')).toHaveText(words.summary);
    const rows = page.locator('[data-test="batch-link"]');
    await expect(rows.nth(2)).toContainText(words.exists);
    await expect(rows.nth(3)).toContainText(words.login);
    await page.getByRole('button', { name: words.save }).click();
    await expect(rows.nth(0).locator('[data-test="batch-state"]')).toHaveText(words.saved);
    const saved = jobs.jobs.find(job => job.added_by_me && job.title === 'Platform Engineer')!;
    await expect.poll(() => applications.applications.get(saved.id)?.status).toBe('saved');
    await expect.poll(() => cv.analyses).toEqual([saved.id]);
    await rows.nth(3).getByRole('button', { name: words.paste }).click();
    await expect(page.getByRole('tab', { name: words.text, exact: true })).toHaveAttribute('aria-selected', 'true');
    await expect(page.getByLabel(words.link)).toHaveValue('https://www.linkedin.com/jobs/view/99');
    expect(errors).toEqual([]);
  });
}

test('the components page shows the kit and resizes it from its controls', async ({ page }) => {
  const errors: string[] = [];
  page.on('pageerror', error => errors.push(error.message));
  await mockProfileService(page);
  await mockJobsService(page);
  await mockApplicationsService(page);
  await page.goto('/components');
  await expect(page.getByRole('heading', { name: 'Components', level: 1 })).toBeVisible();
  const primary = page.locator('[data-test="kit-AppButton"]').getByRole('button', { name: 'primary', exact: true });
  const before = (await primary.boundingBox())!.height;
  await page.locator('[data-test="control-size"]').getByRole('button', { name: 'lg' }).click();
  await expect.poll(async () => (await primary.boundingBox())!.height).toBeGreaterThan(before);
  await page.locator('[data-test="control-border"]').getByRole('button', { name: 'dashed' }).click();
  await expect(page.locator('[data-test="kit-AppCard"]')).toHaveClass(/border-dashed/);
  await expect(page.locator('[data-test="kit-DataTable"]').getByRole('row')).toHaveCount(4);
  expect(errors).toEqual([]);
});
