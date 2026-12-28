import { and, eq } from 'drizzle-orm';
import { db } from '$lib/server/db';
import { userJob } from '$lib/server/db/schema';

export async function recordJobOwner(input: { jobId: string; mediaId: string; userId: string }) {
	await db
		.insert(userJob)
		.values({ jobId: input.jobId, mediaId: input.mediaId, userId: input.userId })
		.onConflictDoNothing();
}

export async function userOwnsJob(userId: string, jobId: string) {
	const rows = await db
		.select({ jobId: userJob.jobId })
		.from(userJob)
		.where(and(eq(userJob.userId, userId), eq(userJob.jobId, jobId)))
		.limit(1);

	return rows.length > 0;
}

export async function jobIdsForUser(userId: string) {
	const rows = await db
		.select({ jobId: userJob.jobId })
		.from(userJob)
		.where(eq(userJob.userId, userId));

	return rows.map((row) => row.jobId);
}

// claimUnownedJobs gives the user the jobs that nobody owns yet.
export async function claimUnownedJobs(userId: string, jobs: { jobId: string; mediaId: string }[]) {
	if (jobs.length === 0) {
		return;
	}

	await db
		.insert(userJob)
		.values(jobs.map(({ jobId, mediaId }) => ({ jobId, mediaId, userId })))
		.onConflictDoNothing();
}
