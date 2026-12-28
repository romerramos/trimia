import { fail, redirect } from '@sveltejs/kit';
import * as core from '$lib/concepts/core';
import * as http from '$lib/concepts/http';
import { userOwnsJob } from '$lib/server/jobs';
import type * as videoSegments from '$lib/concepts/video/segments';
import type { Actions, PageServerLoad, RequestEvent } from './$types';

export const load: PageServerLoad = async (event) => {
	if (!event.locals.user) {
		return redirect(302, '/login');
	}
	if (!(await userOwnsJob(event.locals.user.id, event.params.jobId))) {
		return redirect(302, '/upload');
	}

	const job = await core.fetchJob(event.params.jobId, event.fetch);
	const [media, segments, waveform] = await Promise.all([
		core.fetchMedia(job.mediaId, event.fetch),
		job.analysis ? core.fetchSegments(job.jobId, event.fetch) : undefined,
		core.fetchWaveform(job.mediaId, event.fetch)
	]);

	return {
		user: event.locals.user,
		job,
		media,
		segments,
		waveform,
		sourceUrl: core.previewUrl(job.mediaId),
		downloadUrl: core.downloadUrl(job.jobId)
	};
};

async function denyAccess(event: RequestEvent, action: string) {
	if (!event.locals.user) {
		return fail(401, { message: `You must be logged in to ${action}.` });
	}
	if (!(await userOwnsJob(event.locals.user.id, event.params.jobId))) {
		return fail(403, { message: 'You do not have access to this job.' });
	}
}

export const actions: Actions = {
	saveSegments: async (event) => {
		const denied = await denyAccess(event, 'save segments');
		if (denied) {
			return denied;
		}

		const formData = await event.request.formData();
		const baseVersion = Number(formData.get('baseVersion'));
		const segmentsValue = formData.get('segments');
		const cutStyle = formData.get('cutStyle');

		if (!Number.isFinite(baseVersion) || typeof segmentsValue !== 'string') {
			return fail(400, { message: 'Invalid segment save request.' });
		}

		try {
			const segments = JSON.parse(segmentsValue) as videoSegments.Segment[];
			const result = await core.saveSegments(
				event.params.jobId,
				{ baseVersion, segments, cutStyle: typeof cutStyle === 'string' ? cutStyle : undefined },
				event.fetch
			);

			return { version: result.version, cutStyle: result.cutStyle, pieces: result.pieces };
		} catch (error) {
			return fail(http.errorStatus(error), {
				message: http.errorMessage(error, 'Could not save segment changes.')
			});
		}
	},
	render: async (event) => {
		const denied = await denyAccess(event, 'render');
		if (denied) {
			return denied;
		}

		const formData = await event.request.formData();
		const segmentVersion = Number(formData.get('segmentVersion'));
		const maxHeight = Number(formData.get('maxHeight') ?? 0);
		if (!Number.isFinite(segmentVersion) || !Number.isFinite(maxHeight)) {
			return fail(400, { message: 'Invalid render request.' });
		}

		try {
			await core.startRender(event.params.jobId, { segmentVersion, maxHeight }, event.fetch);
			return { started: true };
		} catch (error) {
			return fail(http.errorStatus(error), {
				message: http.errorMessage(error, 'Could not start the render.')
			});
		}
	}
};
