<script lang="ts">
	import { enhance } from '$app/forms';
	import { invalidateAll } from '$app/navigation';
	import * as Card from '$lib/components/ui/card/index.js';
	import * as studio from '$lib/components/studio';
	import { activeWordId, wordsFromSegments } from '$lib/components/studio/transcript-panel/helpers';
	import type { TimelineItem } from '$lib/components/studio/timeline/types';
	import { itemsFromSegments } from '$lib/components/studio/timeline/helpers';
	import {
		nextPlaybackTick,
		playbackStart,
		stopTime
	} from '$lib/components/studio/video-preview/helpers';
	import { isIndeterminate, isProcessing, isReady, isRendering } from '$lib/concepts/core/service';
	import * as videoSegments from '$lib/concepts/video/segments';
	import * as transcription from '$lib/concepts/video/transcription';
	import { tick } from 'svelte';
	import type { ActionResult, SubmitFunction } from '@sveltejs/kit';
	import type { PageServerData } from './$types';

	let { data }: { data: PageServerData } = $props();
	let player = $state<HTMLVideoElement>();
	let playingPreview = $state(false);
	let activePreviewIndex = $state(-1);
	let previewFrame: number | undefined;
	let currentSourceTime = $state(0);
	let localSegments = $state<videoSegments.Segment[]>([]);
	let segmentVersion = $state(-1);
	let actionError = $state('');
	let saving = $state(false);
	let savingSegmentId = $state('');
	let editedSegmentIds = $state<string[]>([]);
	let transcribeElapsedSeconds = $state(0);
	let saveSegmentsForm = $state<HTMLFormElement>();
	let pendingBaseVersion = $state(0);
	let pendingSegments = $state<videoSegments.Segment[]>([]);
	let pendingCutStyle = $state('');
	// Pieces are the parts of the input the render keeps, computed by the core
	// from the segments and the cut style.
	let pieces = $state<videoSegments.PreviewRange[]>([]);
	let cutStyle = $state('');
	let renderForm = $state<HTMLFormElement>();
	let renderMaxHeight = $state(0);

	const transcript = $derived(transcription.textForDisplay(data.job.analysis));
	const duration = $derived(
		data.job.analysis?.inputDurationSeconds ?? videoSegments.duration(localSegments)
	);
	const ready = $derived(isReady(data.job));
	const processing = $derived(isProcessing(data.job));
	const rendering = $derived(isRendering(data.job));
	const indeterminate = $derived(isIndeterminate(data.job));
	const timelineItems = $derived(itemsFromSegments(localSegments, duration, editedSegmentIds));
	const waitingForWaveform = $derived(
		ready && !data.waveform && data.media.waveformStatus === 'generating'
	);
	const polling = $derived(processing || rendering || waitingForWaveform);
	const trimmedDuration = $derived(videoSegments.previewDuration(pieces));
	const removedDuration = $derived(Math.max(0, duration - trimmedDuration));
	const transcriptWords = $derived(wordsFromSegments(localSegments));
	const currentActiveWordId = $derived(activeWordId(transcriptWords, currentSourceTime));

	$effect.pre(() => {
		// Polling can return data from before the latest save; that is ignored.
		const version = data.segments?.version ?? 0;
		if (version > segmentVersion) {
			localSegments = data.segments?.segments ?? [];
			pieces = data.segments?.pieces ?? [];
			cutStyle = data.segments?.cutStyle ?? '';
			segmentVersion = version;
		}
	});

	$effect(() => {
		if (!polling) {
			return;
		}

		const interval = window.setInterval(() => void invalidateAll(), 2500);
		return () => window.clearInterval(interval);
	});

	$effect(() => {
		if (!indeterminate) {
			transcribeElapsedSeconds = 0;
			return;
		}

		const startedAt = Date.now();
		transcribeElapsedSeconds = 0;

		const interval = window.setInterval(() => {
			transcribeElapsedSeconds = Math.max(0, Math.floor((Date.now() - startedAt) / 1000));
		}, 1000);

		return () => {
			window.clearInterval(interval);
		};
	});

	const seekToSourceTime = (time: number) => {
		pausePreview();
		setSourceTime(time);
	};

	const setSourceTime = (time: number) => {
		if (player) {
			player.currentTime = time;
		}
		currentSourceTime = time;
	};

	const failureMessage = (result: ActionResult, fallback: string) =>
		result.type === 'failure' && result.data?.message ? String(result.data.message) : fallback;

	const enhanceSaveSegments: SubmitFunction = () => {
		return async ({ result }) => {
			if (result.type === 'success' && result.data) {
				segmentVersion = result.data.version;
				cutStyle = result.data.cutStyle;
				pieces = result.data.pieces;
			} else {
				if (segmentVersion === pendingBaseVersion) {
					undoEdit();
				}
				actionError = failureMessage(result, 'Could not save segment changes.');
				// The job may have changed elsewhere, so load its current version.
				await invalidateAll();
			}

			saving = false;
			savingSegmentId = '';
		};
	};

	// Puts back what the edit being saved changed.
	let undoEdit = () => {};

	const saveSegments = (
		nextSegments: videoSegments.Segment[],
		{ editedId = '', nextCutStyle = '' }: { editedId?: string; nextCutStyle?: string }
	) => {
		// Each save builds on the version the previous one returns.
		if (saving) {
			return;
		}
		if (rendering) {
			actionError = 'Wait for the render to finish before editing.';
			return;
		}

		const previous = { localSegments, editedSegmentIds, cutStyle };
		undoEdit = () => ({ localSegments, editedSegmentIds, cutStyle } = previous);

		pausePreview();
		actionError = '';
		saving = true;
		savingSegmentId = editedId;
		pendingBaseVersion = segmentVersion;
		pendingSegments = nextSegments;
		pendingCutStyle = nextCutStyle;
		localSegments = nextSegments;
		cutStyle = nextCutStyle || cutStyle;
		if (editedId && !editedSegmentIds.includes(editedId)) {
			editedSegmentIds = [...editedSegmentIds, editedId];
		}

		void tick().then(() => saveSegmentsForm?.requestSubmit());
	};

	const toggleSegmentIncluded = (segmentId: string, included: boolean) => {
		saveSegments(videoSegments.toggleIncluded(localSegments, segmentId, included), {
			editedId: segmentId
		});
	};

	const addGapToCut = (item: TimelineItem) => {
		if (item.kind !== 'gap') {
			return;
		}

		const manualSegment = videoSegments.createManual({ start: item.start, end: item.end });
		saveSegments(videoSegments.insert(localSegments, manualSegment), {
			editedId: manualSegment.id
		});
	};

	const changeCutStyle = (name: string) => {
		saveSegments(localSegments, { nextCutStyle: name });
	};

	const enhanceRender: SubmitFunction = () => {
		actionError = '';
		return async ({ result }) => {
			if (result.type !== 'success') {
				actionError = failureMessage(result, 'Could not start the render.');
			}
			await invalidateAll();
		};
	};

	const startRender = (maxHeight: number) => {
		pausePreview();
		renderMaxHeight = maxHeight;
		void tick().then(() => renderForm?.requestSubmit());
	};

	const togglePreview = () => {
		if (playingPreview) {
			pausePreview();
			return;
		}

		void playPreview();
	};

	const playPreview = async () => {
		if (!player || pieces.length === 0) {
			return;
		}

		const start = playbackStart(pieces, player.currentTime);
		activePreviewIndex = start.index;
		setSourceTime(start.time);

		playingPreview = true;
		try {
			await player.play();
		} catch {
			// Pausing before playback starts, or a video that can't play, rejects.
			playingPreview = false;
			return;
		}
		previewFrame = window.requestAnimationFrame(tickPreview);
	};

	const pausePreview = () => {
		if (previewFrame) {
			window.cancelAnimationFrame(previewFrame);
			previewFrame = undefined;
		}

		player?.pause();
		playingPreview = false;
	};

	const stopPreview = () => {
		pausePreview();
		activePreviewIndex = -1;
		const time = stopTime(pieces);
		if (time !== undefined) {
			setSourceTime(time);
		}
	};

	const tickPreview = () => {
		if (!player || !playingPreview) {
			return;
		}

		currentSourceTime = player.currentTime;
		const tick = nextPlaybackTick(pieces, activePreviewIndex, player.currentTime);
		if (tick.action === 'stop') {
			stopPreview();
			return;
		}

		if (tick.action === 'next') {
			activePreviewIndex = tick.index;
			setSourceTime(tick.time);
		}

		previewFrame = window.requestAnimationFrame(tickPreview);
	};
</script>

<svelte:head>
	<title>Studio | Trimia</title>
</svelte:head>

<form
	bind:this={saveSegmentsForm}
	method="POST"
	action="?/saveSegments"
	use:enhance={enhanceSaveSegments}
	class="hidden"
>
	<input type="hidden" name="baseVersion" value={pendingBaseVersion} />
	<input type="hidden" name="segments" value={JSON.stringify(pendingSegments)} />
	<input type="hidden" name="cutStyle" value={pendingCutStyle} />
</form>

<form
	bind:this={renderForm}
	method="POST"
	action="?/render"
	use:enhance={enhanceRender}
	class="hidden"
>
	<input type="hidden" name="segmentVersion" value={segmentVersion} />
	<input type="hidden" name="maxHeight" value={renderMaxHeight} />
</form>

<main class="h-dvh overflow-hidden bg-background px-4 py-3 sm:px-6 lg:px-8">
	<section class="mx-auto flex h-full w-full max-w-7xl flex-col gap-3">
		<header class="flex items-center justify-between gap-4">
			<div>
				<h1 class="text-2xl font-semibold tracking-tight">Trimia Studio</h1>
				<p class="text-xs text-muted-foreground">Job {data.job.jobId}</p>
			</div>
		</header>

		{#if processing}
			<studio.ProcessingStatus
				phase={data.job.phase}
				progress={data.job.progress}
				{indeterminate}
				elapsedSeconds={transcribeElapsedSeconds}
			/>
		{/if}

		{#if data.job.error}
			<Card.Root class="border-destructive/40 bg-destructive/5">
				<Card.Header>
					<Card.Title>Analysis failed</Card.Title>
					<Card.Description>{data.job.error}</Card.Description>
				</Card.Header>
			</Card.Root>
		{/if}

		{#if ready && data.segments}
			<studio.RenderPanel
				cutStyles={data.segments.cutStyles}
				{cutStyle}
				render={data.job.render}
				{rendering}
				{saving}
				disabled={pieces.length === 0 || saving || segmentVersion < 0}
				downloadUrl={data.downloadUrl}
				onCutStyleChange={changeCutStyle}
				onRender={startRender}
			/>
		{/if}

		{#if actionError}
			<Card.Root class="shrink-0 border-destructive/40 bg-destructive/5">
				<Card.Content class="py-3 text-sm text-destructive">{actionError}</Card.Content>
			</Card.Root>
		{/if}

		<div class="grid min-h-0 flex-1 gap-3 lg:grid-cols-[minmax(0,1.7fr)_minmax(21rem,0.85fr)]">
			<studio.VideoPreview
				bind:player
				sourceUrl={data.sourceUrl}
				{ready}
				disabled={pieces.length === 0}
				playing={playingPreview}
				{currentSourceTime}
				{duration}
				onTimeUpdate={(time) => (currentSourceTime = time)}
				onToggle={togglePreview}
				onStop={stopPreview}
			/>

			<studio.TranscriptPanel
				words={transcriptWords}
				activeWordId={currentActiveWordId}
				fallbackTranscript={transcript}
				onSeek={seekToSourceTime}
			/>
		</div>

		<studio.Timeline
			items={timelineItems}
			waveform={data.waveform}
			previewRanges={pieces}
			{duration}
			{trimmedDuration}
			{removedDuration}
			{currentSourceTime}
			{playingPreview}
			{saving}
			{savingSegmentId}
			onSeek={seekToSourceTime}
			onAddGap={addGapToCut}
			onToggleSegment={toggleSegmentIncluded}
			onDragTime={seekToSourceTime}
			onRefresh={() => void invalidateAll()}
		/>
	</section>
</main>
