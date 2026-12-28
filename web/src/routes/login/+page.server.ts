import { auth } from '$lib/server/auth';
import { fail, redirect } from '@sveltejs/kit';
import { APIError } from 'better-auth/api';
import type { Actions, PageServerLoad } from './$types';

export const load: PageServerLoad = (event) => {
	if (event.locals.user) {
		return redirect(302, '/upload');
	}
	return {};
};

function field(formData: FormData, name: string) {
	return formData.get(name)?.toString() ?? '';
}

function authFailure(error: unknown, fallback: string) {
	if (error instanceof APIError) {
		return fail(400, { message: error.message || fallback });
	}

	console.error(fallback, error);
	return fail(500, { message: `${fallback}. Try again later.` });
}

export const actions: Actions = {
	signInEmail: async (event) => {
		const formData = await event.request.formData();
		const email = field(formData, 'email');
		const password = field(formData, 'password');

		try {
			await auth.api.signInEmail({
				body: {
					email,
					password,
					callbackURL: '/upload'
				}
			});
		} catch (error) {
			return authFailure(error, 'Signin failed');
		}

		return redirect(302, '/upload');
	},
	signUpEmail: async (event) => {
		const formData = await event.request.formData();
		const email = field(formData, 'email');
		const password = field(formData, 'password');
		const confirmPassword = field(formData, 'confirmPassword');
		const name = field(formData, 'name');

		if (password !== confirmPassword) {
			return fail(400, { message: 'Passwords do not match' });
		}

		if (password.length < 8) {
			return fail(400, { message: 'Password must be at least 8 characters long' });
		}

		try {
			await auth.api.signUpEmail({
				body: {
					email,
					password,
					name,
					callbackURL: '/upload'
				}
			});
		} catch (error) {
			return authFailure(error, 'Registration failed');
		}

		return redirect(302, '/upload');
	}
};
