import { and, eq, inArray } from 'drizzle-orm';
import { db } from '$lib/server/db';
import { user, userJob } from '$lib/server/db/schema';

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

export async function allocateJobsToUser(
	email: string,
	jobs: { jobId: string; mediaId: string }[]
) {
	const users = await db.select({ id: user.id }).from(user).where(eq(user.email, email)).limit(1);
	const targetUser = users[0];
	if (!targetUser || jobs.length === 0) {
		return { allocated: 0 };
	}

	const existingRows = await db
		.select({ jobId: userJob.jobId })
		.from(userJob)
		.where(
			jobs.length === 1
				? eq(userJob.jobId, jobs[0].jobId)
				: inArray(
						userJob.jobId,
						jobs.map((job) => job.jobId)
					)
		);
	const existing = new Set(existingRows.map((row) => row.jobId));
	const missingJobs = jobs.filter((job) => !existing.has(job.jobId));
	if (missingJobs.length === 0) {
		return { allocated: 0 };
	}

	await db.insert(userJob).values(
		missingJobs.map((job) => ({
			jobId: job.jobId,
			mediaId: job.mediaId,
			userId: targetUser.id
		}))
	);

	return { allocated: missingJobs.length };
}
