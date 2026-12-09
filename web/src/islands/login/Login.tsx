import { useEffect, useState, type FormEvent, type ReactNode } from "react";

import {
  getAuthInstance,
  postAuthForgot,
  postAuthLogin,
} from "@app/api/actions";
import { messageOf } from "@app/api/transport";
import { Button } from "@app/components/Button";
import { TextField } from "@app/components/TextField";
import { Wordmark } from "@app/components/Wordmark";
import { leaveFor } from "@app/leave";

/**
 * The only document a signed-out visitor loads: a few kilobytes instead of the whole
 * application. Each user signs in with a username and a password of their own.
 *
 * A forgotten password is offered only where the instance can mail a link, to an address the
 * user proved: elsewhere the form would say "look in your inbox" and lie, and somebody locked
 * out asks whoever else signs in for a link instead.
 */
export function Login() {
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [email, setEmail] = useState("");
  const [recovery, setRecovery] = useState(false);
  const [forgot, setForgot] = useState(false);
  const [sent, setSent] = useState(false);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    getAuthInstance().then(
      (i) => setRecovery(i.recovery),
      () => setRecovery(false),
    );
  }, []);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      if (forgot) {
        await postAuthForgot({ email });
        setSent(true);
        setBusy(false);
      } else {
        await postAuthLogin({ username, password });
        leaveFor("/");
      }
    } catch (err) {
      setError(messageOf(err));
      setBusy(false);
    }
  };

  const switchTo = (to: boolean) => {
    setForgot(to);
    setSent(false);
    setError("");
  };

  return (
    <Shell title={<Wordmark />}>
      {forgot ? (
        <p className="text-sm text-muted">
          The address you added to your account. A link to set a new password
          goes to it, if it is one.
        </p>
      ) : null}
      <form className="flex flex-col gap-3" onSubmit={submit}>
        {forgot ? (
          <TextField
            name="email"
            type="email"
            autoComplete="email"
            autoCapitalize="none"
            spellCheck={false}
            placeholder="Email"
            aria-label="Email"
            className="w-full"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            autoFocus
          />
        ) : (
          <>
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
            <TextField
              name="password"
              type="password"
              autoComplete="current-password"
              placeholder="Password"
              aria-label="Password"
              className="w-full"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </>
        )}
        {error ? <p className="text-sm text-accent">{error}</p> : null}
        {sent ? (
          <p className="text-sm text-good">
            If that address is on an account here, a link is on its way. It
            works for a day.
          </p>
        ) : null}
        <Button
          type="submit"
          variant="solid"
          className="justify-center"
          disabled={
            busy ||
            (forgot
              ? email.trim() === ""
              : username.trim() === "" || password === "")
          }
        >
          {forgot ? "Send me a link" : "Sign in"}
        </Button>
      </form>
      {recovery || forgot ? (
        <Button
          variant="link"
          className="self-start"
          onClick={() => switchTo(!forgot)}
        >
          {forgot ? "Back to signing in" : "Forgot your password?"}
        </Button>
      ) : null}
    </Shell>
  );
}

/** A page of the sign-in island: a title, and what it asks. */
export function Shell({
  title,
  children,
}: {
  title: ReactNode;
  children: ReactNode;
}) {
  return (
    <main className="mx-auto flex min-h-dvh w-full max-w-sm flex-col justify-center gap-5 px-(--h-padding)">
      <h1 className="text-2xl font-semibold">{title}</h1>
      {children}
    </main>
  );
}
