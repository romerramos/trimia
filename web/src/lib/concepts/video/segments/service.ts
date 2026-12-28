import type { ManualInput, PreviewRange, Segment } from './types';

export function sortByStart(segments: Segment[]) {
	return segments.toSorted((a, b) => a.start - b.start);
}

export function included(segments: Segment[]) {
	return segments.filter((segment) => segment.included);
}

export function duration(segments: Segment[]) {
	return Math.max(...segments.map((segment) => segment.end), 0);
}

export function toggleIncluded(segments: Segment[], segmentId: string, nextIncluded: boolean) {
	return segments.map((segment) =>
		segment.id === segmentId ? { ...segment, included: nextIncluded } : segment
	);
}

export function createManual({ start, end, now = Date.now() }: ManualInput): Segment {
	return {
		id: `manual_${now.toString(36)}_${Math.round(start * 1000).toString(36)}`,
		start,
		end,
		text: '',
		source: 'manual',
		included: true,
		words: []
	};
}

export function insert(segments: Segment[], segment: Segment) {
	return sortByStart([...segments, segment]);
}

// removedRanges returns the parts of the input between the kept ranges.
export function removedRanges(kept: PreviewRange[], duration: number) {
	const removed: PreviewRange[] = [];
	let cursor = 0;
	for (const range of kept) {
		if (range.start > cursor) {
			removed.push({ start: cursor, end: range.start });
		}
		cursor = Math.max(cursor, range.end);
	}
	if (cursor < duration) {
		removed.push({ start: cursor, end: duration });
	}
	return removed;
}

export function previewDuration(ranges: PreviewRange[]) {
	return ranges.reduce((total, range) => total + range.end - range.start, 0);
}
