import { fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { Account } from "@app/api/types";
import { Accounts } from "@app/islands/app/Accounts";
import { mount } from "@app/test/harness";

const account: Account = {
  id: 1,
  platform: "instagram",
  username: "studio",
  name: "",
  picture: "",
  state: "connected",
  problem: "",
  tokenExpires: 0,
  connected: 0,
  connectedBy: null,
};

const postAccountsCheck = vi.fn();

vi.mock("@app/api/actions", () => ({
  getAccounts: () => Promise.resolve({ accounts: [account] }),
  getAuthMe: () =>
    Promise.resolve({ instagram: true, publicUrl: "https://p.example" }),
  postAccountsCheck: (id: number) => postAccountsCheck(id),
  postAccountsDisconnect: () => Promise.resolve(),
  deleteAccountsById: () => Promise.resolve(),
}));

afterEach(() => vi.clearAllMocks());

describe("accounts", () => {
  it("checks an account and says how each step went, up to the one that failed", async () => {
    postAccountsCheck.mockResolvedValue({
      ok: false,
      steps: [
        { name: "Token", ok: true, said: "Works for @studio." },
        {
          name: "Publishing",
          ok: false,
          said: "Instagram: no permission (code 10).",
        },
      ],
    });
    mount(<Accounts />);
    fireEvent.click(await screen.findByRole("button", { name: "Check" }));
    expect(await screen.findByText("Works for @studio.")).toBeTruthy();
    expect(
      screen.getByText("Instagram: no permission (code 10)."),
    ).toBeTruthy();
    expect(postAccountsCheck).toHaveBeenCalledWith(1);
    fireEvent.click(screen.getByRole("button", { name: "Check again" }));
    await waitFor(() => expect(postAccountsCheck).toHaveBeenCalledTimes(2));
  });
});
