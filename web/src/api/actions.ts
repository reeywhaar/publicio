import { ApiError, query, request } from "@app/api/transport";
import type {
  Account,
  Check,
  LinkInfo,
  MadeLink,
  Me,
  Notify,
  Media,
  Platform,
  Post,
  PostInput,
  PostList,
  Relay,
  RelayInput,
  Proxy,
  ProxyInput,
  Scope,
  SessionInfo,
  Token,
  User,
} from "@app/api/types";

/** Named mechanically from the route, so a call site and a handler find each other by grep. */

export const getAuthInstance = () =>
  request<{ recovery: boolean }>("/api/auth/instance");

export const postAuthLogin = (body: { username: string; password: string }) =>
  request<void>("/api/auth/login", { method: "POST", body });

export const postAuthForgot = (body: { email: string }) =>
  request<void>("/api/auth/forgot", { method: "POST", body });

export const postAuthLinkCheck = (body: { token: string }) =>
  request<LinkInfo>("/api/auth/link/check", { method: "POST", body });

export const postAuthLink = (body: {
  token: string;
  /** Read only from an invitation, which makes the user. */
  username: string;
  password: string;
}) => request<void>("/api/auth/link", { method: "POST", body });

export const postAuthLogout = () =>
  request<void>("/api/auth/logout", { method: "POST" });

export const getAuthMe = () => request<Me>("/api/auth/me");

export const putAuthPassword = (body: { current: string; password: string }) =>
  request<void>("/api/auth/password", { method: "PUT", body });

export const putAuthNotify = (body: Notify) =>
  request<{ user: User }>("/api/auth/notify", { method: "PUT", body });

export const postAuthEmail = (body: { email: string }) =>
  request<void>("/api/auth/email", { method: "POST", body });

export const postAuthEmailConfirm = (body: { code: string }) =>
  request<{ user: User }>("/api/auth/email/confirm", { method: "POST", body });

export const deleteAuthEmail = () =>
  request<void>("/api/auth/email", { method: "DELETE" });

export const getAuthSessions = () =>
  request<{ sessions: SessionInfo[] }>("/api/auth/sessions");

export const deleteAuthSessionsById = (id: string) =>
  request<void>(`/api/auth/sessions/${encodeURIComponent(id)}`, {
    method: "DELETE",
  });

export const deleteAuthSessions = () =>
  request<void>("/api/auth/sessions", { method: "DELETE" });

export const getUsers = () => request<{ users: User[] }>("/api/users");

export const postUsersInvitations = () =>
  request<MadeLink>("/api/users/invitations", { method: "POST" });

export const postUsersReset = (id: number) =>
  request<MadeLink>(`/api/users/${id}/reset`, { method: "POST" });

export const deleteUsersById = (id: number) =>
  request<void>(`/api/users/${id}`, { method: "DELETE" });

export const getAuthTokens = () =>
  request<{ tokens: Token[] }>("/api/auth/tokens");

export const postAuthTokens = (body: {
  name: string;
  scope: Scope;
  expiresIn: string;
  idleFor: string;
}) =>
  request<{ token: Token; secret: string }>("/api/auth/tokens", {
    method: "POST",
    body,
  });

export const postAuthTokensByIdExtend = (id: string) =>
  request<{ token: Token }>(
    `/api/auth/tokens/${encodeURIComponent(id)}/extend`,
    { method: "POST" },
  );

export const deleteAuthTokensById = (id: string) =>
  request<void>(`/api/auth/tokens/${encodeURIComponent(id)}`, {
    method: "DELETE",
  });

export const postAuthAgentAccess = (body: { scope: Scope }) =>
  request<{ url: string; token: Token; linkEnds: number }>(
    "/api/auth/agent-access",
    { method: "POST", body },
  );

export const getSettingsRelay = () => request<Relay>("/api/settings/relay");

export const getSettingsProxy = () => request<Proxy>("/api/settings/proxy");

export const putSettingsProxy = (body: ProxyInput) =>
  request<Proxy>("/api/settings/proxy", { method: "PUT", body });

export const deleteSettingsProxy = () =>
  request<void>("/api/settings/proxy", { method: "DELETE" });

export const postSettingsProxyCheck = (body: ProxyInput) =>
  request<void>("/api/settings/proxy/check", { method: "POST", body });

export const putSettingsRelay = (body: RelayInput) =>
  request<Relay>("/api/settings/relay", { method: "PUT", body });

export const deleteSettingsRelay = () =>
  request<void>("/api/settings/relay", { method: "DELETE" });

export const postSettingsRelayCheck = (body: RelayInput) =>
  request<void>("/api/settings/relay/check", { method: "POST", body });

export const postSettingsRelayTest = (body: { to: string }) =>
  request<void>("/api/settings/relay/test", { method: "POST", body });

export const getPlatforms = () =>
  request<{ platforms: Platform[] }>("/api/platforms");

export const getAccounts = () =>
  request<{ accounts: Account[] }>("/api/accounts");

export const postAccountsDisconnect = (id: number) =>
  request<void>(`/api/accounts/${id}/disconnect`, { method: "POST" });

/** Tries everything publishing to an account takes, short of publishing: up to half a minute. */
export const postAccountsCheck = (id: number) =>
  request<Check>(`/api/accounts/${id}/check`, { method: "POST" });

export const deleteAccountsById = (id: number) =>
  request<void>(`/api/accounts/${id}`, { method: "DELETE" });

export const getPosts = (
  ask: {
    status?: string;
    account?: number;
    tag?: string;
    limit?: number;
    offset?: number;
  },
  signal?: AbortSignal,
) => request<PostList>(`/api/posts${query(ask)}`, { signal });

export const getPostsById = (id: string) =>
  request<{ post: Post }>(`/api/posts/${id}`);

export const postPosts = (body: PostInput) =>
  request<{ post: Post }>("/api/posts", { method: "POST", body });

/**
 * Has Instagram make a post as the editor has it, saved or not, and leave it unpublished: up to a
 * minute.
 */
export const postPostsCheck = (body: PostInput) =>
  request<Check>("/api/posts/check", { method: "POST", body });

export const putPostsById = (id: string, body: PostInput) =>
  request<{ post: Post }>(`/api/posts/${id}`, { method: "PUT", body });

/** A post's tags and nothing else, whatever its status. */
export const putPostsByIdTags = (id: string, tags: string[]) =>
  request<{ post: Post }>(`/api/posts/${id}/tags`, {
    method: "PUT",
    body: { tags },
  });

export const deletePostsById = (id: string) =>
  request<void>(`/api/posts/${id}`, { method: "DELETE" });

/**
 * A picture, sent as itself: the one request whose body is not JSON, and so the one that does
 * not go through request().
 */
export async function postMedia(file: File): Promise<{ media: Media }> {
  let response: Response;
  try {
    response = await fetch("/api/media", {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": file.type || "application/octet-stream" },
      body: file,
    });
  } catch {
    throw new ApiError(
      0,
      "unreachable",
      "The server could not be reached. Check your connection and try again.",
    );
  }
  const text = await response.text();
  if (!response.ok) {
    let refusal: { code?: string; message?: string } = {};
    try {
      refusal = JSON.parse(text) as typeof refusal;
    } catch {
      // A proxy's page: its status is all there is to say.
    }
    throw new ApiError(
      response.status,
      refusal.code ?? "invalid",
      refusal.message ??
        (response.status === 413
          ? "That picture is too large for the server to take."
          : "The picture could not be uploaded."),
    );
  }
  return JSON.parse(text) as { media: Media };
}
