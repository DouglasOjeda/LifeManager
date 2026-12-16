import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";
import { useNavigate, useSearchParams } from "react-router";
import { ApiError, apiFetch } from "@/core/api/client";
import { loginPath, safeNext } from "./redirect";

export type Role = "owner" | "editor" | "viewer";

/** Body of POST /auth/login and GET /auth/me. */
export interface Me {
  user: { id: string; email: string; display_name: string };
  household: { id: string; name: string; role: Role };
}

export interface LoginInput {
  email: string;
  password: string;
}

export const authKeys = {
  me: ["auth", "me"] as const,
};

function isUnauthenticated(err: unknown): boolean {
  return err instanceof ApiError && err.status === 401;
}

/** The logged in user, or null when there is no session. */
export async function fetchMe(): Promise<Me | null> {
  try {
    return await apiFetch<Me>("/auth/me");
  } catch (err) {
    if (isUnauthenticated(err)) return null;
    throw err;
  }
}

/** `data` is the user, null when logged out, undefined while loading. */
export function useMe() {
  return useQuery({ queryKey: authKeys.me, queryFn: fetchMe });
}

/**
 * Returns a function that forgets the session in the browser: drops every
 * cached query (financial data must not outlive the session), records "logged
 * out" so the login page does not refetch /me, and goes to /login.
 */
export function useEndSession() {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  return useCallback(
    (next?: string) => {
      queryClient.clear();
      queryClient.setQueryData<Me | null>(authKeys.me, null);
      void navigate(loginPath(next), { replace: true });
    },
    [queryClient, navigate],
  );
}

export function useLogin() {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  return useMutation({
    mutationFn: (input: LoginInput) =>
      apiFetch<Me>("/auth/login", { method: "POST", body: input }),
    onSuccess: (me) => {
      queryClient.setQueryData<Me | null>(authKeys.me, me);
      void navigate(safeNext(searchParams.get("next")), { replace: true });
    },
  });
}

export function useLogout() {
  const endSession = useEndSession();
  return useMutation({
    mutationFn: async () => {
      try {
        await apiFetch<void>("/auth/logout", { method: "POST" });
      } catch (err) {
        // The session already expired on the server: that is logged out too.
        if (isUnauthenticated(err)) return;
        throw err;
      }
    },
    onSuccess: () => endSession(),
  });
}
