import { describe, expect, it } from 'vitest';
import { removedRanges } from './service';

describe('removedRanges', () => {
	it('returns the time between and around the kept ranges', () => {
		const kept = [
			{ start: 1, end: 3 },
			{ start: 5, end: 8 }
		];

		expect(removedRanges(kept, 10)).toEqual([
			{ start: 0, end: 1 },
			{ start: 3, end: 5 },
			{ start: 8, end: 10 }
		]);
	});

	it('removes everything when nothing is kept', () => {
		expect(removedRanges([], 4)).toEqual([{ start: 0, end: 4 }]);
	});
});
