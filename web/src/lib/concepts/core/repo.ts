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

const apiUrl = env.TRIMIA_API_URL ?? 'http://127.0.0.1:3333';

function endpoint(path: string) {
	return new URL(path, apiUrl).toString();
}

function jsonRequest(method: 'POST' | 'PUT', body: unknown): RequestInit {
	return { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) };
}

export async function fetchJob(jobId: string, fetcher: typeof fetch): Promise<Job> {
	const response = await fetcher(endpoint(`/api/jobs/${jobId}`));
	return parseJsonResponse<Job>(response, 'load job');
}

export async function fetchJobs(fetcher: typeof fetch): Promise<JobsResponse> {
	const response = await fetcher(endpoint('/api/jobs'));
	return parseJsonResponse<JobsResponse>(response, 'load jobs');
}

export async function fetchSegments(
	jobId: string,
	fetcher: typeof fetch
): Promise<SegmentsResponse | undefined> {
	const response = await fetcher(endpoint(`/api/jobs/${jobId}/segments`));
	if (response.status === 409) {
		return undefined;
	}
	return parseJsonResponse<SegmentsResponse>(response, 'load segments');
}

export async function fetchWaveform(
	mediaId: string,
	fetcher: typeof fetch
): Promise<Waveform | undefined> {
	const response = await fetcher(endpoint(`/api/media/${mediaId}/waveform`));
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
	const response = await fetcher(
		endpoint(`/api/jobs/${jobId}/segments`),
		jsonRequest('PUT', input)
	);

	return parseJsonResponse<SaveSegmentsResponse>(response, 'save segments');
}

export async function startRender(
	jobId: string,
	input: RenderInput,
	fetcher: typeof fetch
): Promise<Render> {
	const response = await fetcher(
		endpoint(`/api/jobs/${jobId}/render`),
		jsonRequest('POST', {
			segmentVersion: input.segmentVersion,
			output: { overwrite: true },
			renderOptions: { maxHeight: input.maxHeight }
		})
	);

	return parseJsonResponse<Render>(response, 'start render');
}

export async function fetchMedia(mediaId: string, fetcher: typeof fetch): Promise<Media> {
	const response = await fetcher(endpoint(`/api/media/${mediaId}`));
	return parseJsonResponse<Media>(response, 'load media');
}

export function uploadUrl(): string {
	return endpoint('/api/media');
}

export function previewUrl(mediaId: string): string {
	return endpoint(`/api/media/${mediaId}/preview`);
}

export function downloadUrl(jobId: string): string {
	return endpoint(`/api/jobs/${jobId}/download`);
}

export async function createJob(
	mediaId: string,
	fetcher: typeof fetch
): Promise<CreateJobResponse> {
	const response = await fetcher(
		endpoint('/api/jobs'),
		jsonRequest('POST', {
			mediaId,
			options: {
				removeSilence: true,
				removeFillerWords: true,
				detectLanguage: true
			}
		})
	);

	return parseJsonResponse<CreateJobResponse>(response, 'create job');
}
