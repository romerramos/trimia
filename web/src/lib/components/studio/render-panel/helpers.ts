export const resolutions = [
	{ maxHeight: 0, label: 'Original' },
	{ maxHeight: 2160, label: '4K' },
	{ maxHeight: 1080, label: '1080p' },
	{ maxHeight: 720, label: '720p' }
];

export function styleLabel(name: string) {
	return name.charAt(0).toUpperCase() + name.slice(1);
}
