import { QueryClient } from "@tanstack/react-query";
import { ApiError } from "@/core/api/client";

const MAX_QUERY_RETRIES = 1;

/** Retrying a 4xx gives the same answer, so only retry network and 5xx errors. */
export function shouldRetryQuery(failureCount: number, error: Error): boolean {
  if (error instanceof ApiError && error.status >= 400 && error.status < 500) {
    return false;
  }
  return failureCount < MAX_QUERY_RETRIES;
}

export function createQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: 30_000,
        retry: shouldRetryQuery,
      },
      mutations: {
        retry: 0,
      },
    },
  });
}

export const queryClient = createQueryClient();
