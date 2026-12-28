import { env } from '$env/dynamic/private';
import { parseJsonResponse } from '$lib/concepts/http';
import type {
	CreateJobResponse,
	Job,
	JobsResponse,
	Media,
	Render,
	RenderInput,
	SaveSegmentsInput,
	SaveSegmentsResponse,
	SegmentsResponse,
	Waveform
} from './types';

export const apiUrl = env.TRIMIA_API_URL ?? 'http://127.0.0.1:3333';

export async function fetchJob(jobId: string, fetcher: typeof fetch): Promise<Job> {
	const response = await fetcher(new URL(`/api/jobs/${jobId}`, apiUrl));
	return parseJsonResponse<Job>(response, 'load job');
}

export async function fetchJobs(fetcher: typeof fetch): Promise<JobsResponse> {
	const response = await fetcher(new URL('/api/jobs', apiUrl));
	return parseJsonResponse<JobsResponse>(response, 'load jobs');
}

export async function fetchSegments(
	jobId: string,
	fetcher: typeof fetch
): Promise<SegmentsResponse | undefined> {
	const response = await fetcher(new URL(`/api/jobs/${jobId}/segments`, apiUrl));
	if (response.status === 409) {
		return undefined;
	}
	return parseJsonResponse<SegmentsResponse>(response, 'load segments');
}

export async function fetchWaveform(
	mediaId: string,
	fetcher: typeof fetch
): Promise<Waveform | undefined> {
	const response = await fetcher(new URL(`/api/media/${mediaId}/waveform`, apiUrl));
	if (response.status === 409 || response.status === 404) {
		return undefined;
	}
	return parseJsonResponse<Waveform>(response, 'load waveform');
}

export async function saveSegments(
	jobId: string,
	input: SaveSegmentsInput,
	fetcher: typeof fetch
): Promise<SaveSegmentsResponse> {
	const response = await fetcher(new URL(`/api/jobs/${jobId}/segments`, apiUrl), {
		method: 'PUT',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify(input)
	});

	return parseJsonResponse<SaveSegmentsResponse>(response, 'save segments');
}

export async function startRender(
	jobId: string,
	input: RenderInput,
	fetcher: typeof fetch
): Promise<Render> {
	const response = await fetcher(new URL(`/api/jobs/${jobId}/render`, apiUrl), {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({
			segmentVersion: input.segmentVersion,
			output: { overwrite: true },
			renderOptions: { maxHeight: input.maxHeight }
		})
	});

	return parseJsonResponse<Render>(response, 'start render');
}

export async function fetchMedia(mediaId: string, fetcher: typeof fetch): Promise<Media> {
	const response = await fetcher(new URL(`/api/media/${mediaId}`, apiUrl));
	return parseJsonResponse<Media>(response, 'load media');
}

export function sourceUrl(mediaId: string): string {
	return new URL(`/api/media/${mediaId}/source`, apiUrl).toString();
}

export function previewUrl(mediaId: string): string {
	return new URL(`/api/media/${mediaId}/preview`, apiUrl).toString();
}

export function downloadUrl(jobId: string): string {
	return new URL(`/api/jobs/${jobId}/download`, apiUrl).toString();
}

export async function createJob(
	mediaId: string,
	fetcher: typeof fetch
): Promise<CreateJobResponse> {
	const response = await fetcher(new URL('/api/jobs', apiUrl), {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({
			mediaId,
			options: {
				removeSilence: true,
				removeFillerWords: true,
				detectLanguage: true
			}
		})
	});

	return parseJsonResponse<CreateJobResponse>(response, 'create job');
}
