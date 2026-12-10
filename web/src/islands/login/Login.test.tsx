import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "@app/api/transport";
import { Login } from "@app/islands/login/Login";

const getAuthInstance = vi.fn();
const postAuthLogin = vi.fn();
const postAuthForgot = vi.fn();
const leaveFor = vi.fn();

vi.mock("@app/api/actions", () => ({
  getAuthInstance: () => getAuthInstance(),
  postAuthLogin: (body: unknown) => postAuthLogin(body),
  postAuthForgot: (body: unknown) => postAuthForgot(body),
}));
vi.mock("@app/leave", () => ({ leaveFor: (path: string) => leaveFor(path) }));

afterEach(() => vi.clearAllMocks());

const type = (label: string, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });

describe("signing in", () => {
  it("goes to the queue once the username and password match", async () => {
    getAuthInstance.mockResolvedValue({ recovery: false });
    postAuthLogin.mockResolvedValue(undefined);
    render(<Login />);
    type("Username", "ada");
    type("Password", "a good password");
    fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
    await waitFor(() => expect(leaveFor).toHaveBeenCalledWith("/"));
    expect(postAuthLogin).toHaveBeenCalledWith({
      username: "ada",
      password: "a good password",
    });
  });

  it("says what the server said when they do not", async () => {
    getAuthInstance.mockResolvedValue({ recovery: false });
    postAuthLogin.mockRejectedValue(
      new ApiError(
        401,
        "unauthenticated",
        "That username and password do not match.",
      ),
    );
    render(<Login />);
    type("Username", "ada");
    type("Password", "not it");
    fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
    expect(
      await screen.findByText("That username and password do not match."),
    ).toBeTruthy();
    expect(leaveFor).not.toHaveBeenCalled();
  });

  it("offers no forgotten password where no mail can go", async () => {
    getAuthInstance.mockResolvedValue({ recovery: false });
    render(<Login />);
    await waitFor(() => expect(getAuthInstance).toHaveBeenCalled());
    expect(
      screen.queryByRole("button", { name: "Forgot your password?" }),
    ).toBeNull();
  });

  it("asks for an address where mail can go, and says a link is on its way", async () => {
    getAuthInstance.mockResolvedValue({ recovery: true });
    postAuthForgot.mockResolvedValue(undefined);
    render(<Login />);
    fireEvent.click(
      await screen.findByRole("button", { name: "Forgot your password?" }),
    );
    expect(screen.queryByLabelText("Password")).toBeNull();
    type("Email", "ada@example.com");
    fireEvent.click(screen.getByRole("button", { name: "Send me a link" }));
    expect(await screen.findByText(/reset link is on its way/)).toBeTruthy();
    expect(postAuthForgot).toHaveBeenCalledWith({ email: "ada@example.com" });
  });
});
