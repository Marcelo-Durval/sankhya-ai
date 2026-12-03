import { writable } from 'svelte/store';
import type { RecordModel } from 'pocketbase';

/** Registro do usuário autenticado (collection `users`). */
export type AppUser = RecordModel & {
	nome?: string;
	email?: string;
	username?: string;
	/** admin | operador | leitor — ver src/lib/config/app.ts */
	papel?: string;
	ativo?: boolean;
};

export const authStore = writable<AppUser | null>(null);
