import { expect, test } from '@playwright/test';

import { installResourcePageAPI, resourcePage } from './fixtures/api.js';

test.use({ baseURL: process.env.HIVEMIND_ACCEPTANCE_URL || 'http://127.0.0.1:4176' });

test('event log polls at the chosen interval and pauses while an operator reads an event', async ({
	page
}) => {
	const first = {
		id: 'event-first',
		type: 'container',
		severity: 'info',
		title: 'QA first event',
		description: 'Details for the first event',
		timestamp: '2026-01-01T00:00:00Z',
		createdAt: '2026-01-01T00:00:00Z'
	};
	await page.clock.install();
	await installResourcePageAPI(page, {
		responses: {
			'/events/stats': {
				success: true,
				data: { total: 1, info: 1, success: 0, warning: 0, error: 0 }
			}
		}
	});
	let rows = [first];
	let requests = 0;
	await page.route(/\/api\/events(?:\?|$)/, (route) => {
		requests++;
		return route.fulfill({ json: resourcePage(rows) });
	});
	await page.goto('/events');
	await expect(page.getByText(first.title, { exact: true })).toBeVisible();

	await page.getByRole('combobox', { name: 'Refresh frequency', exact: true }).selectOption('5000');
	rows = [{ ...first, id: 'event-second', title: 'QA second event' }, first];
	await page.clock.fastForward(5100);
	await expect(page.getByText('QA second event', { exact: true })).toBeVisible();

	const pause = page.getByRole('button', { name: 'Pause refresh', exact: true });
	const resume = page.getByRole('button', { name: 'Resume refresh', exact: true });
	await pause.click();
	await expect(resume).toBeVisible();
	const pausedAt = requests;
	rows = [{ ...first, id: 'event-third', title: 'QA third event' }, ...rows];
	await page.clock.fastForward(10_000);
	expect(requests).toBe(pausedAt);
	await expect(page.getByText('QA third event', { exact: true })).toHaveCount(0);

	await resume.click();
	await expect(page.getByText('QA third event', { exact: true })).toBeVisible();
	await page.getByRole('button', { name: 'Expand row', exact: true }).last().click();
	await expect(page.getByText(first.description, { exact: true })).toBeVisible();
	await expect(resume).toBeVisible();
	const reviewingAt = requests;
	rows = [{ ...first, id: 'event-fourth', title: 'QA fourth event' }, ...rows];
	await page.clock.fastForward(10_000);
	expect(requests).toBe(reviewingAt);
	await expect(page.getByText(first.description, { exact: true })).toBeVisible();
	await expect(page.getByText('QA fourth event', { exact: true })).toHaveCount(0);
});
