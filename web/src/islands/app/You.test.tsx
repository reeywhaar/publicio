import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "@app/api/transport";
import type { Me } from "@app/api/types";
import { You } from "@app/islands/app/You";
import { mount } from "@app/test/harness";

const me = (email: string): Me => ({
  ok: true,
  version: "dev",
  publicUrl: "http://localhost",
  mail: true,
  instagram: true,
  user: {
    id: 1,
    username: "ada",
    email,
    created: 0,
    notify: { published: true, failed: true, tokens: false },
  },
});

const getAuthMe = vi.fn();
const putAuthNotify = vi.fn();

vi.mock("@app/api/actions", () => ({
  getAuthMe: () => getAuthMe(),
  putAuthNotify: (b: unknown) => putAuthNotify(b),
  deleteAuthEmail: () => Promise.resolve(),
  postAuthLogout: () => Promise.resolve(),
  putAuthPassword: () => Promise.resolve(),
  postAuthEmail: () => Promise.resolve(),
  postAuthEmailConfirm: () => Promise.resolve({}),
}));

afterEach(() => vi.clearAllMocks());

describe("you", () => {
  it("shows each setting as it is, with nothing to type into", async () => {
    getAuthMe.mockResolvedValue(me("ada@example.com"));
    mount(<You />);
    expect(await screen.findByText("ada@example.com")).toBeTruthy();
    expect(
      screen.getByText("Post published, post failed to publish"),
    ).toBeTruthy();
    expect(screen.queryByRole("textbox")).toBeNull();
  });

  it("changes what is mailed in a dialog, saved whole", async () => {
    getAuthMe.mockResolvedValue(me("ada@example.com"));
    putAuthNotify.mockResolvedValue({ user: {} });
    mount(<You />);
    const row = (
      await screen.findByText("Post published, post failed to publish")
    ).closest("li")!;
    fireEvent.click(within(row).getByRole("button", { name: "Change…" }));
    fireEvent.click(
      screen.getByRole("checkbox", {
        name: "Account connection issues",
      }),
    );
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() =>
      expect(putAuthNotify).toHaveBeenCalledWith({
        published: true,
        failed: true,
        tokens: true,
      }),
    );
  });

  it("keeps a refused change in its dialog, with the server's words", async () => {
    getAuthMe.mockResolvedValue(me("ada@example.com"));
    putAuthNotify.mockRejectedValue(
      new ApiError(500, "internal", "Something went wrong here."),
    );
    mount(<You />);
    const row = (
      await screen.findByText("Post published, post failed to publish")
    ).closest("li")!;
    fireEvent.click(within(row).getByRole("button", { name: "Change…" }));
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("Something went wrong here.")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Save" })).toBeTruthy();
  });

  it("asks about mail only once there is an email to send it to", async () => {
    getAuthMe.mockResolvedValue(me(""));
    mount(<You />);
    expect(await screen.findByText(/Needed for password resets/)).toBeTruthy();
    expect(screen.queryByText("Mail me about")).toBeNull();
    expect(screen.getByRole("button", { name: "Add…" })).toBeTruthy();
  });
});
