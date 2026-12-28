import { describe, expect, it } from 'vitest';
import { errorMessage, errorStatus, parseJsonResponse } from './utils';

describe('http errors', () => {
	it('keeps the message and status of a failed Trimia request', async () => {
		const response = new Response('{"error":"segment version conflict"}', { status: 409 });
		const failure = await parseJsonResponse(response, 'save segments').catch((error) => error);

		expect(errorMessage(failure, 'fallback')).toBe(
			'Could not save segments: segment version conflict'
		);
		expect(errorStatus(failure)).toBe(409);
	});

	it('shows bodies that are not JSON as they are', async () => {
		const response = new Response('bad gateway', { status: 502 });
		const failure = await parseJsonResponse(response, 'load job').catch((error) => error);

		expect(errorMessage(failure, 'fallback')).toBe('Could not load job: bad gateway');
	});

	it('uses the fallback for anything that is not an error', () => {
		expect(errorMessage(undefined, 'fallback')).toBe('fallback');
		expect(errorStatus(undefined)).toBe(500);
	});
});
