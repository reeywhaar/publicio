import { fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "@app/api/transport";
import { EmailDialog } from "@app/islands/app/EmailDialog";
import { mount } from "@app/test/harness";

const postAuthEmail = vi.fn();
const postAuthEmailConfirm = vi.fn();

vi.mock("@app/api/actions", () => ({
  postAuthEmail: (b: unknown) => postAuthEmail(b),
  postAuthEmailConfirm: (b: unknown) => postAuthEmailConfirm(b),
}));

afterEach(() => vi.clearAllMocks());

describe("adding an email", () => {
  it("sends a code to the address, and takes it back", async () => {
    postAuthEmail.mockResolvedValue(undefined);
    postAuthEmailConfirm.mockResolvedValue({ user: {} });
    const onClose = vi.fn();
    mount(<EmailDialog open current="" onClose={onClose} />);
    fireEvent.change(screen.getByLabelText("Email"), {
      target: { value: " ada@example.com " },
    });
    fireEvent.click(screen.getByRole("button", { name: "Send a code" }));
    expect(await screen.findByText(/sent to ada@example.com/)).toBeTruthy();
    expect(postAuthEmail).toHaveBeenCalledWith({ email: "ada@example.com" });
    fireEvent.change(screen.getByLabelText("Code"), {
      target: { value: "abcd efgh" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Confirm" }));
    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(postAuthEmailConfirm).toHaveBeenCalledWith({ code: "abcd efgh" });
  });

  it("says a wrong code is wrong and keeps waiting for the right one", async () => {
    postAuthEmail.mockResolvedValue(undefined);
    postAuthEmailConfirm.mockRejectedValue(
      new ApiError(400, "invalid", "That code is wrong."),
    );
    const onClose = vi.fn();
    mount(<EmailDialog open current="ada@example.com" onClose={onClose} />);
    fireEvent.change(screen.getByLabelText("New email"), {
      target: { value: "ada@new.example.com" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Send a code" }));
    fireEvent.change(await screen.findByLabelText("Code"), {
      target: { value: "nope" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Confirm" }));
    expect(await screen.findByText("That code is wrong.")).toBeTruthy();
    expect(onClose).not.toHaveBeenCalled();
  });
});
