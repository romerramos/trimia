import { json } from '@sveltejs/kit';
import * as core from '$lib/concepts/core';
import * as http from '$lib/concepts/http';
import { recordJobOwner } from '$lib/server/jobs';
import type { RequestHandler } from './$types';

export const POST: RequestHandler = async (event) => {
	if (!event.locals.user) {
		return json({ message: 'You must be logged in to create jobs.' }, { status: 401 });
	}

	const body = (await event.request.json()) as { mediaId?: unknown };
	if (typeof body.mediaId !== 'string' || body.mediaId.length === 0) {
		return json({ message: 'Missing uploaded media ID.' }, { status: 400 });
	}

	try {
		const job = await core.createJob(body.mediaId, event.fetch);
		await recordJobOwner({ jobId: job.jobId, mediaId: job.mediaId, userId: event.locals.user.id });
		return json({ jobId: job.jobId });
	} catch (error) {
		return json(
			{ message: http.errorMessage(error, 'Could not create job.') },
			{ status: http.errorStatus(error) }
		);
	}
};
