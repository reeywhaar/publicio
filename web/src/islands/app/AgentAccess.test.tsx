import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { Token } from "@app/api/types";
import { AgentAccessMenu, left } from "@app/islands/app/AgentAccess";
import { mount } from "@app/test/harness";

const now = Math.floor(Date.now() / 1000);

const agent = (over: Partial<Token>): Token => ({
  id: "a1b2c3d4e5f60718",
  name: "Agent access a1b2c3",
  scope: "write",
  created: now - 60,
  lastUsed: 0,
  expires: now + 25 * 60 + 30,
  idle: 0,
  ends: now + 25 * 60 + 30,
  expired: false,
  temporary: true,
  ...over,
});

const getAuthTokens = vi.fn();
const postAuthAgentAccess = vi.fn();
const postAuthTokensByIdExtend = vi.fn();
const deleteAuthTokensById = vi.fn();

vi.mock("@app/api/actions", () => ({
  getAuthTokens: () => getAuthTokens(),
  postAuthAgentAccess: (b: unknown) => postAuthAgentAccess(b),
  postAuthTokensByIdExtend: (id: string) => postAuthTokensByIdExtend(id),
  deleteAuthTokensById: (id: string) => deleteAuthTokensById(id),
}));

afterEach(() => vi.clearAllMocks());

const open = async () =>
  fireEvent.click(await screen.findByRole("button", { name: "Agent access" }));

describe("agent access", () => {
  it("says how long is left in hours and minutes", () => {
    expect(left(now + 25 * 60 + 30, now)).toBe("25m");
    expect(left(now + 86 * 60, now)).toBe("1h 26m");
    expect(left(now - 5, now)).toBe("0m");
  });

  it("lists the agents let in, and none whose token is not one or has run out", async () => {
    getAuthTokens.mockResolvedValue({
      tokens: [
        agent({}),
        agent({ id: "gone", name: "Agent access 999999", expired: true }),
        agent({ id: "kept", name: "laptop", temporary: false }),
      ],
    });
    mount(<AgentAccessMenu />);
    await open();
    const panel = await screen.findByRole("dialog", { name: "Agent access" });
    expect(within(panel).getByText("Agent access a1b2c3")).toBeTruthy();
    expect(within(panel).getByText(/reads and writes · 25m left/)).toBeTruthy();
    expect(within(panel).queryByText("Agent access 999999")).toBeNull();
    expect(within(panel).queryByText("laptop")).toBeNull();
  });

  it("gives one more time, and revokes another, each at a press", async () => {
    getAuthTokens.mockResolvedValue({ tokens: [agent({})] });
    postAuthTokensByIdExtend.mockResolvedValue({ token: agent({}) });
    deleteAuthTokensById.mockResolvedValue(undefined);
    mount(<AgentAccessMenu />);
    await open();
    fireEvent.click(await screen.findByRole("button", { name: "+30 min" }));
    await waitFor(() =>
      expect(postAuthTokensByIdExtend).toHaveBeenCalledWith("a1b2c3d4e5f60718"),
    );
    fireEvent.click(screen.getByRole("button", { name: "Revoke" }));
    await waitFor(() =>
      expect(deleteAuthTokensById).toHaveBeenCalledWith("a1b2c3d4e5f60718"),
    );
  });

  it("makes a link that writes unless asked for one that reads", async () => {
    getAuthTokens.mockResolvedValue({ tokens: [] });
    postAuthAgentAccess.mockResolvedValue({
      url: "https://publicio.example.com/agent-access/c0de",
      token: agent({}),
      linkEnds: now + 300,
    });
    mount(<AgentAccessMenu />);
    await open();
    expect(await screen.findByText("No agent has access now.")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "New link…" }));
    fireEvent.click(await screen.findByRole("button", { name: "Make link" }));
    await waitFor(() =>
      expect(postAuthAgentAccess).toHaveBeenCalledWith({ scope: "write" }),
    );
    expect(
      await screen.findByText("https://publicio.example.com/agent-access/c0de"),
    ).toBeTruthy();
    expect(screen.getByRole("button", { name: "Copy & close" })).toBeTruthy();
  });
});
