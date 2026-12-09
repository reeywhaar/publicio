import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { LinkPage } from "@app/islands/login/LinkPage";

const postAuthLinkCheck = vi.fn();
const postAuthLink = vi.fn();
const leaveFor = vi.fn();

vi.mock("@app/api/actions", () => ({
  postAuthLinkCheck: (b: unknown) => postAuthLinkCheck(b),
  postAuthLink: (b: unknown) => postAuthLink(b),
}));
vi.mock("@app/leave", () => ({ leaveFor: (path: string) => leaveFor(path) }));

afterEach(() => vi.clearAllMocks());

const type = (label: string, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });

describe("a link", () => {
  it("of an invitation asks for a username and a password, and nothing else", async () => {
    postAuthLinkCheck.mockResolvedValue({
      kind: "invitation",
      username: "",
      expires: 2_000_000_000,
    });
    postAuthLink.mockResolvedValue(undefined);
    render(<LinkPage token="t0ken" />);
    expect(await screen.findByText("Welcome to publicio")).toBeTruthy();
    expect(screen.queryByLabelText("Email")).toBeNull();
    expect(screen.queryByLabelText("Name")).toBeNull();
    type("Username", "ada");
    type("Password", "a good password");
    type("The password again", "a good password");
    fireEvent.click(screen.getByRole("button", { name: "Save and sign in" }));
    await waitFor(() => expect(leaveFor).toHaveBeenCalledWith("/"));
    expect(postAuthLink).toHaveBeenCalledWith({
      token: "t0ken",
      username: "ada",
      password: "a good password",
    });
  });

  it("for a reset shows whose it is, and sends only the password", async () => {
    postAuthLinkCheck.mockResolvedValue({
      kind: "reset",
      username: "ada",
      expires: 2_000_000_000,
    });
    postAuthLink.mockResolvedValue(undefined);
    render(<LinkPage token="t0ken" />);
    expect(await screen.findByText("Set a new password")).toBeTruthy();
    const username = screen.getByLabelText("Username") as HTMLInputElement;
    expect(username.readOnly && username.value === "ada").toBe(true);
    type("Password", "a good password");
    type("The password again", "a good password");
    fireEvent.click(screen.getByRole("button", { name: "Save and sign in" }));
    await waitFor(() =>
      expect(postAuthLink).toHaveBeenCalledWith({
        token: "t0ken",
        username: "",
        password: "a good password",
      }),
    );
  });

  it("that works no longer says so", async () => {
    postAuthLinkCheck.mockRejectedValue(new Error("gone"));
    render(<LinkPage token="t0ken" />);
    expect(await screen.findByText(/has been used, replaced/)).toBeTruthy();
  });
});
