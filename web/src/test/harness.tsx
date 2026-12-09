import type { ReactElement } from "react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render } from "@testing-library/react";

import { ConfirmProvider } from "@app/components/Confirm";

/**
 * A component under a query client of its own.
 *
 * Its own, per render: a client shared between tests carries one test's cached data into the
 * next one, and the failure looks like the component rather than the harness. Retries off, so a
 * test that asserts a refusal waits once rather than three times.
 */
export function mount(ui: ReactElement) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  const wrap = (node: ReactElement) => (
    <QueryClientProvider client={client}>
      <ConfirmProvider>{node}</ConfirmProvider>
    </QueryClientProvider>
  );
  const view = render(wrap(ui));
  return {
    ...view,
    client,
    rerender: (next: ReactElement) => view.rerender(wrap(next)),
  };
}

/** Lets React finish work that waitFor may have returned in the middle of. */
export const settle = () => act(async () => {});
