import { useEffect, useState, type FormEvent } from "react";

import { postAuthLink, postAuthLinkCheck } from "@app/api/actions";
import type { LinkInfo } from "@app/api/types";
import { messageOf } from "@app/api/transport";
import { Button } from "@app/components/Button";
import { TextField } from "@app/components/TextField";
import { Wordmark } from "@app/components/Wordmark";
import { dateTime } from "@app/format";
import { leaveFor } from "@app/leave";
import { Shell } from "@app/islands/login/Login";

/** What the server refuses anything shorter than. */
const PASSWORD_MIN = 8;

/**
 * What a link opens, /password#…: an invitation, which makes a user, or a reset. Whether it
 * works, and whose it is, is asked before anybody types a password into it. Using it signs in: a sign-in form straight
 * after would ask somebody to prove what they just proved.
 *
 * The token is the fragment, which no request carries; it is posted in a body.
 */
export function LinkPage({ token }: { token: string }) {
  // What the link is for; undefined while it is asked, null when it works no longer.
  const [link, setLink] = useState<LinkInfo | null | undefined>(undefined);
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [again, setAgain] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!token) {
      setLink(null);
      return;
    }
    postAuthLinkCheck({ token }).then(setLink, () => setLink(null));
  }, [token]);

  if (link === null) {
    return (
      <Shell title={<Wordmark />}>
        <p className="text-sm text-muted">
          That link has been used, replaced or has expired. Ask somebody who
          signs in here for a new one; or, on the server, run{" "}
          <code className="font-mono text-xs text-fg">
            docker exec publicio publicio user invite
          </code>
          .
        </p>
        <a href="/login" className="text-sm underline">
          Go to the sign-in
        </a>
      </Shell>
    );
  }

  if (link === undefined) {
    return (
      <Shell title={<Wordmark />}>
        <p className="text-sm text-muted">Checking the link…</p>
      </Shell>
    );
  }

  const invited = link.kind === "invitation";

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    // Caught here because the server cannot: it gets one password, not the two typed.
    if (password.length < PASSWORD_MIN) {
      setError(`A password is at least ${PASSWORD_MIN} characters.`);
      return;
    }
    if (password !== again) {
      setError("The two passwords are not the same.");
      return;
    }
    setBusy(true);
    setError("");
    try {
      await postAuthLink({
        token,
        username: invited ? username : "",
        password,
      });
      leaveFor("/");
    } catch (err) {
      setError(messageOf(err));
      setBusy(false);
    }
  };

  return (
    <Shell title={invited ? "Welcome to publicio" : "Set a new password"}>
      <p className="text-sm text-muted">
        {invited
          ? "Choose the username and password you sign in with."
          : "Choose a new password. Every browser signed in as you is signed out."}
      </p>
      <form className="flex flex-col gap-3" onSubmit={submit}>
        {invited ? (
          <TextField
            name="username"
            autoComplete="username"
            autoCapitalize="none"
            spellCheck={false}
            placeholder="Username"
            aria-label="Username"
            className="w-full"
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            autoFocus
          />
        ) : (
          // The username these are the credentials of, which a password manager saves with the
          // password. Read-only rather than disabled: a disabled field is left out of the form,
          // and a password manager passes it over.
          <TextField
            name="username"
            autoComplete="username"
            aria-label="Username"
            readOnly
            className="w-full read-only:cursor-default read-only:bg-fill read-only:text-muted"
            value={link.username}
          />
        )}
        <TextField
          name="password"
          type="password"
          autoComplete="new-password"
          placeholder={`Password, at least ${PASSWORD_MIN} characters`}
          aria-label="Password"
          className="w-full"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          autoFocus={!invited}
        />
        <TextField
          name="again"
          type="password"
          autoComplete="new-password"
          placeholder="The password again"
          aria-label="The password again"
          className="w-full"
          value={again}
          onChange={(e) => setAgain(e.target.value)}
        />
        {error ? <p className="text-sm text-accent">{error}</p> : null}
        <Button
          type="submit"
          variant="solid"
          className="justify-center"
          disabled={
            busy ||
            (invited && username.trim() === "") ||
            password === "" ||
            again === ""
          }
        >
          Save and sign in
        </Button>
      </form>
      <p className="text-xs text-muted">
        The link works once, until {dateTime(link.expires)}.
      </p>
    </Shell>
  );
}
