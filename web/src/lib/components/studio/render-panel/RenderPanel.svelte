<script lang="ts">
	import { Button } from '$lib/components/ui/button/index.js';
	import * as Card from '$lib/components/ui/card/index.js';
	import type * as core from '$lib/concepts/core';
	import { formatTime } from '../helpers';
	import { resolutions, styleLabel } from './helpers';

	let {
		cutStyles,
		cutStyle,
		render,
		rendering,
		saving,
		disabled,
		downloadUrl,
		onCutStyleChange,
		onRender
	}: {
		cutStyles: core.CutStyle[];
		cutStyle: string;
		render?: core.Render;
		rendering: boolean;
		saving: boolean;
		disabled: boolean;
		downloadUrl: string;
		onCutStyleChange: (name: string) => void;
		onRender: (maxHeight: number) => void;
	} = $props();

	let maxHeight = $state(0);

	const selectedStyle = $derived(cutStyles.find((style) => style.name === cutStyle));
	const selectClass =
		'h-8 rounded-md border bg-background px-2 text-sm shadow-xs focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none disabled:opacity-50';
</script>

<Card.Root class="shrink-0 shadow-sm">
	<Card.Content class="flex flex-col gap-3 py-3 lg:flex-row lg:items-center lg:justify-between">
		<div class="flex flex-wrap items-center gap-x-4 gap-y-2">
			<label class="flex items-center gap-2 text-sm">
				<span class="font-medium">Cut style</span>
				<select
					class={selectClass}
					value={cutStyle}
					disabled={rendering || saving || cutStyles.length === 0}
					onchange={(event) => onCutStyleChange(event.currentTarget.value)}
				>
					{#each cutStyles as style (style.name)}
						<option value={style.name}>{styleLabel(style.name)}</option>
					{/each}
				</select>
			</label>
			{#if selectedStyle}
				<span class="text-xs text-muted-foreground">{selectedStyle.description}</span>
			{/if}
		</div>

		<div class="flex flex-wrap items-center gap-3">
			{#if rendering}
				<div class="flex min-w-48 items-center gap-2 text-sm">
					<div class="h-2 flex-1 overflow-hidden rounded-full bg-muted">
						<div
							class="h-full rounded-full bg-primary transition-all duration-500"
							style={`width: ${Math.max(render?.progress ?? 0, 4)}%`}
						></div>
					</div>
					<span class="text-muted-foreground tabular-nums"
						>Rendering {Math.round(render?.progress ?? 0)}%</span
					>
				</div>
			{:else if render?.status === 'completed' && render.result}
				<span class="text-sm text-muted-foreground">
					{formatTime(render.result.outputDurationSeconds)} · {Math.round(
						render.result.removedPercent
					)}% removed
				</span>
				<Button href={downloadUrl} variant="outline" size="sm" download={render.result.filename}
					>Download</Button
				>
			{:else if render?.status === 'failed'}
				<span class="text-sm text-destructive">Render failed: {render.error}</span>
			{/if}

			<label class="flex items-center gap-2 text-sm">
				<span class="font-medium">Resolution</span>
				<select class={selectClass} bind:value={maxHeight} disabled={rendering}>
					{#each resolutions as resolution (resolution.maxHeight)}
						<option value={resolution.maxHeight}>{resolution.label}</option>
					{/each}
				</select>
			</label>
			<Button size="sm" disabled={disabled || rendering} onclick={() => onRender(maxHeight)}>
				{render?.status === 'completed' ? 'Render again' : 'Render video'}
			</Button>
		</div>
	</Card.Content>
</Card.Root>
