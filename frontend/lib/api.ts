import createFetchClient from "openapi-fetch";
import createClient from "openapi-react-query";
import {redirect} from "react-router-dom";

import {problemMessage} from "@/lib/problemText";

import type {Problem, paths} from "@/contracts/core/v1/schema";

export type {Problem};

// Query errors are the problem body; errors thrown by unwrap also carry an Error message.
export type ApiError = Problem & {message?: string};

const problemFrom = (status: number, title: string, body?: unknown): Problem => {
  const info = body && typeof body === "object" && !Array.isArray(body) ? body as Partial<Problem> : undefined;
  // 5xx problems carry no detail; the title keeps notifications from going blank.
  if (typeof info?.code === "string" && typeof info.status === "number") {
    return {...info, detail: info.detail || info.title} as Problem;
  }
  return {type: "about:blank", title, status, code: "internal", request_id: "", detail: title};
};

export const http = createFetchClient<paths>({
  baseUrl: "/api",
  credentials: "include",
  // Read globalThis.fetch dynamically so test mocks applied after module load work.
  fetch: (request) => globalThis.fetch(request),
  bodySerializer: (body) => {
    if (
      typeof body === "string" ||
      (body as unknown) instanceof Blob ||
      (body as unknown) instanceof ArrayBuffer ||
      ArrayBuffer.isView(body) ||
      (body as unknown) instanceof FormData
    ) {
      return body as unknown as BodyInit;
    }
    return JSON.stringify(body);
  },
});

http.use({
  onResponse: async ({response, schemaPath}) => {
    if (response.status >= 400) {
      let body: unknown;
      try {
        body = await response.clone().json();
      } catch {
        // Bodies that are not problems (proxies, plain-text routes) are normalized below.
      }
      const problem = problemFrom(response.status, response.statusText || "Error", body);
      const requestId = problem.request_id;
      if (response.status !== 401) {
        console.error("API Error:", {
          operation: schemaPath,
          status: response.status,
          requestId: requestId && /^[A-Za-z0-9._:-]{1,128}$/.test(requestId) ? requestId : undefined,
          errorType: "ApiError",
        });
      }
      const headers = new Headers(response.headers);
      headers.delete("Content-Length");
      headers.delete("Content-Encoding");
      headers.set("Content-Type", "application/problem+json");
      return Response.json(problem, {status: response.status, statusText: response.statusText, headers});
    }
  },
  onError: async ({error}) => {
    if (error instanceof Error && error.name === "AbortError") {
      return;
    }
    return Response.json(
      {...problemFrom(500, "Network Error"), detail: "Не удалось выполнить запрос"} satisfies Problem,
      {status: 500},
    );
  },
});

export const api = createClient(http);

type FetchPromise<T> = Promise<{
  data?: T;
  error?: unknown;
  response: Response;
}>;

type UnwrapFn = {
  <T>(promise: FetchPromise<T>): Promise<T>;
  <A extends unknown[], T>(fn: (...args: A) => FetchPromise<T>): (...args: A) => Promise<T>;
};

export const unwrap: UnwrapFn = ((
  arg: FetchPromise<unknown> | ((...args: unknown[]) => FetchPromise<unknown>),
) => {
  if (typeof arg === "function") {
    return async (...args: unknown[]) => unwrap(arg(...args));
  }
  return (async () => {
    const {data, error, response} = await arg;
    if (!response.ok || error || !data) {
      const problem = problemFrom(response.status, response.statusText || "Error", error);
      throw Object.assign(new Error(problemMessage(problem)), problem);
    }
    return data;
  })();
}) as UnwrapFn;

// Route-loader variant that converts 401/404 into React Router redirect/error responses.
export const unwrapLoader = async <T,>(promise: FetchPromise<T>): Promise<T> => {
  try {
    return await unwrap(promise);
  } catch (err) {
    const problem = err as Partial<Problem>;
    if (problem.status === 404) {
      throw new Response(problem.detail || problem.title || "Not Found", {status: 404});
    }
    if (problem.status === 401) {
      throw redirect("/auth/login");
    }
    throw err;
  }
};
