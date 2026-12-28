import { error, isHttpError } from '@sveltejs/kit';

export async function parseJsonResponse<T>(response: Response, action: string): Promise<T> {
	if (response.ok) {
		return (await response.json()) as T;
	}

	const detail = errorDetail(await response.text()) || response.statusText;
	error(response.status, `Could not ${action}: ${detail}`);
}

// errorDetail reads the message from a Trimia core error body, which is JSON
// such as {"error": "decode request", "detail": "unexpected EOF"}.
export function errorDetail(body: string) {
	try {
		const { error, detail } = JSON.parse(body) as { error?: string; detail?: string };
		return [error, detail].filter(Boolean).join(': ') || body;
	} catch {
		return body;
	}
}

// errorMessage also reads SvelteKit's HttpError, which is not an Error.
export function errorMessage(error: unknown, fallback: string) {
	if (isHttpError(error)) {
		return error.body.message;
	}
	return error instanceof Error ? error.message : fallback;
}

export function errorStatus(error: unknown) {
	return isHttpError(error) ? error.status : 500;
}
