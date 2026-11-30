import { useSyncExternalStore } from 'react';
import { isAuthenticated } from '@/lib/auth';

const noSubscribe = () => () => {};

/** Whether a member is signed in. The server render assumes yes, so signed-in pages don't flash a sign-in prompt. */
export function useSignedIn() {
    return useSyncExternalStore(noSubscribe, isAuthenticated, () => true);
}
