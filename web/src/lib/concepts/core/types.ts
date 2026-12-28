import type * as segments from '$lib/concepts/video/segments';

export type Media = {
	mediaId: string;
	filename: string;
	contentType: string;
	sizeBytes: number;
	durationSeconds: number;
	status: string;
	previewStatus: string;
	previewProgress: number;
	previewError?: string;
	waveformStatus: string;
	waveformError?: string;
	createdAt: string;
};

export type Job = {
	jobId: string;
	mediaId: string;
	status: string;
	phase: string;
	progress: number;
	cutStyle: string;
	render?: Render;
	analysis?: {
		inputDurationSeconds: number;
		estimatedOutputDurationSeconds: number;
		estimatedRemovedSeconds: number;
		estimatedRemovedPercent: number;
		originalTranscript: string;
		cleanTranscript: string;
		segmentsUrl: string;
	};
	error?: string;
	createdAt: string;
	updatedAt: string;
};

export type Render = {
	renderId: string;
	status: string;
	phase: string;
	progress: number;
	error?: string;
	result?: {
		filename: string;
		downloadUrl: string;
		inputDurationSeconds: number;
		outputDurationSeconds: number;
		removedSeconds: number;
		removedPercent: number;
	};
};

export type CutStyle = {
	name: string;
	description: string;
};

export type JobSummary = Pick<
	Job,
	| 'jobId'
	| 'mediaId'
	| 'status'
	| 'phase'
	| 'progress'
	| 'analysis'
	| 'error'
	| 'createdAt'
	| 'updatedAt'
> & {
	filename?: string;
	media?: Media;
};

export type JobsResponse = {
	jobs: JobSummary[];
};

export type SegmentsResponse = {
	jobId: string;
	version: number;
	segments: segments.Segment[];
	cutStyle: string;
	cutStyles: CutStyle[];
	pieces: segments.PreviewRange[];
};

export type Waveform = {
	mediaId: string;
	durationSeconds: number;
	samplesPerSecond: number;
	peaks: number[][];
};

export type SaveSegmentsInput = {
	baseVersion: number;
	segments: segments.Segment[];
	cutStyle?: string;
};

export type SaveSegmentsResponse = {
	version: number;
	cutStyle: string;
	pieces: segments.PreviewRange[];
};

export type RenderInput = {
	segmentVersion: number;
	maxHeight: number;
};

export type CreateJobResponse = Job;
