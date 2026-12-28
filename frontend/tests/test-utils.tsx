import {MantineProvider} from "@mantine/core";
import {QueryClient, QueryClientProvider} from "@tanstack/react-query";
import {cleanup, render, type RenderOptions, type RenderResult} from "@testing-library/react";
import React, {type ReactElement, type ReactNode} from "react";
import {createMemoryRouter, RouterProvider} from "react-router-dom";

import {QueryState} from "@/components/shared/QueryState";
import {RouteError} from "@/components/shared/RouteError";
import {SessionContext} from "@/contexts/SessionContext";

import type {RouteObject} from "react-router-dom";

export const setupDOMEnvironment = (): (() => void) => () => {
  cleanup();
  document.body.innerHTML = "";
};

const AllTheProviders = ({children}: { children: ReactNode }) => {
  const [client] = React.useState(
    () =>
      new QueryClient({
        defaultOptions: {queries: {retry: false, gcTime: 0}},
      }),
  );
  return (
    <QueryClientProvider client={client}>
      <SessionContext.Provider
        value={{
          user: null,
          isLoading: false,
          isAuthenticated: false,
          isAdmin: false,
          setUser: () => {},
          refetchUser: async () => {},
        }}
      >
        <MantineProvider env="test">
          {children}
        </MantineProvider>
      </SessionContext.Provider>
    </QueryClientProvider>
  );
};

export const renderWithProviders = (
  ui: ReactElement,
  options?: Omit<RenderOptions, "wrapper"> & {route?: string; routes?: RouteObject[]},
): RenderResult & {router: ReturnType<typeof createMemoryRouter>} => {
  const {route = "/", routes, ...renderOptions} = options ?? {};
  const router = createMemoryRouter(routes ?? [{path: "*", element: ui}], {initialEntries: [route]});
  return {...render(<RouterProvider router={router} />, {
    wrapper: AllTheProviders,
    ...renderOptions,
  }), router};
};

export const renderRoute = (
  ui: ReactElement, path: string, loader: RouteObject["loader"], route: string,
): RenderResult => renderWithProviders(ui, {route, routes: [{path, element: ui, loader,
  errorElement: <RouteError />, hydrateFallbackElement: <QueryState />} ]});

export * from "@testing-library/react";

const problemCodes: Record<number, string> = {400: "invalid", 401: "unauthenticated", 403: "forbidden", 404: "not_found", 409: "conflict"};

export const requestUrl = (input: RequestInfo | URL): string =>
  input instanceof Request ? input.url : String(input);

export const requestInit = async (input: RequestInfo | URL, init?: RequestInit): Promise<RequestInit> => {
  if (!(input instanceof Request)) {
    return init ?? {};
  }
  const body = input.body ? await input.clone().text() : undefined;
  return {method: input.method, headers: input.headers, body, ...init};
};

export const problemResponse = (status: number, detail: string, extra: Record<string, unknown> = {}): Response =>
  Response.json(
    {type: "about:blank", title: "", status, code: problemCodes[status] ?? "internal", detail, request_id: "", ...extra},
    {status, headers: {"Content-Type": "application/problem+json"}},
  );
