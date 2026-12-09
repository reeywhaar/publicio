import { useEffect, useState, type FormEvent, type ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import {
  deleteAuthEmail,
  deleteAuthSessions,
  deleteAuthSessionsById,
  getAuthMe,
  getAuthSessions,
  postAuthLogout,
  putAuthPassword,
  putAuthNotify,
} from "@app/api/actions";
import { qk } from "@app/api/keys";
import { messageOf } from "@app/api/transport";
import type { Notify, SessionInfo } from "@app/api/types";
import { Button } from "@app/components/Button";
import { useConfirm } from "@app/components/Confirm";
import { Dialog } from "@app/components/Dialog";
import { DummyRows } from "@app/components/Dummy";
import { Field } from "@app/components/Field";
import { Panel } from "@app/components/Panel";
import { TextField } from "@app/components/TextField";
import { ago, dateTime } from "@app/format";
import { EmailDialog } from "@app/islands/app/EmailDialog";
import { leaveFor } from "@app/leave";

/** What the server refuses anything shorter than. */
const PASSWORD_MIN = 8;

const notices: { key: keyof Notify; label: string }[] = [
  { key: "published", label: "A post of mine is published" },
  { key: "failed", label: "A post of mine is not published" },
  { key: "tokens", label: "An account I connected needs connecting again" },
];

/** What is mailed, in a few words: "posts published or not, and accounts to connect again". */
function mailedAbout(n: Notify): string {
  const posts =
    n.published && n.failed
      ? "posts published or not"
      : n.published
        ? "posts published"
        : n.failed
          ? "posts not published"
          : "";
  const parts = [posts, n.tokens ? "accounts to connect again" : ""].filter(
    Boolean,
  );
  return parts.length ? parts.join(", and ") : "nothing";
}

/**
 * Who is signed in: a row each for their username, email, what they are mailed about, and
 * password. Nothing is changed in place: each row's button opens a dialog that is saved whole, or
 * refused leaving everything as it was.
 *
 * The email row is drawn only where there is a relay to prove one through, or an address already:
 * explaining whoever runs the instance's job to everybody is aimed at somebody not reading it.
 */
export function You() {
  const me = useQuery({ queryKey: qk.me, queryFn: getAuthMe });
  const client = useQueryClient();
  const confirm = useConfirm();
  const [open, setOpen] = useState<"email" | "notify" | "password" | null>(
    null,
  );
  const close = () => setOpen(null);
  const forget = useMutation({
    mutationFn: deleteAuthEmail,
    onSuccess: () => {
      client.invalidateQueries({ queryKey: qk.me });
      client.invalidateQueries({ queryKey: qk.users });
    },
  });
  const signOut = useMutation({
    mutationFn: postAuthLogout,
    onSuccess: () => leaveFor("/login"),
  });
  const user = me.data?.user;
  const relay = me.data?.mail ?? false;

  return (
    <Panel title="You" state={me}>
      <ul className="flex flex-col divide-y divide-line rounded-lg border border-line bg-bg">
        <Row label="Username" value={user?.username} />
        {relay || user?.email ? (
          <Row
            label="Email"
            value={
              user?.email || (
                <span className="text-muted">
                  None: a forgotten password cannot be mailed
                </span>
              )
            }
            actions={
              <>
                {relay ? (
                  <Button onClick={() => setOpen("email")}>
                    {user?.email ? "Change…" : "Add…"}
                  </Button>
                ) : null}
                {user?.email ? (
                  <Button
                    variant="danger"
                    disabled={forget.isPending}
                    onClick={async () => {
                      if (
                        await confirm({
                          title: "Remove your email?",
                          message:
                            "Nothing is mailed to you from then on, and a forgotten password cannot be.",
                          confirm: "Remove",
                          danger: true,
                        })
                      ) {
                        forget.mutate();
                      }
                    }}
                  >
                    Remove…
                  </Button>
                ) : null}
              </>
            }
          />
        ) : null}
        {user?.email ? (
          <Row
            label="Mail me about"
            value={mailedAbout(user.notify)}
            actions={<Button onClick={() => setOpen("notify")}>Change…</Button>}
          />
        ) : null}
        <Row
          label="Password"
          value={<span className="text-muted">Set</span>}
          actions={<Button onClick={() => setOpen("password")}>Change…</Button>}
        />
      </ul>
      <div className="mt-3 flex flex-wrap items-center gap-2">
        <Button onClick={() => signOut.mutate()} disabled={signOut.isPending}>
          Sign out
        </Button>
        {forget.error || signOut.error ? (
          <p className="text-sm text-accent">
            {messageOf(forget.error ?? signOut.error)}
          </p>
        ) : null}
      </div>
      {user ? (
        <NotifyDialog
          open={open === "notify"}
          notify={user.notify}
          onClose={close}
        />
      ) : null}
      <EmailDialog
        open={open === "email"}
        current={user?.email ?? ""}
        onClose={close}
      />
      <PasswordDialog open={open === "password"} onClose={close} />
    </Panel>
  );
}

/** A setting: what it is, what it is set to, and the ways to change it. */
function Row({
  label,
  value,
  actions,
}: {
  label: string;
  value: ReactNode;
  actions?: ReactNode;
}) {
  return (
    <li className="flex flex-wrap items-center gap-x-3 gap-y-1 px-(--h-padding) py-2.5">
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="caps text-[0.625rem] text-muted">{label}</span>
        <span className="text-sm break-words">{value}</span>
      </div>
      {actions ? <div className="flex gap-2">{actions}</div> : null}
    </li>
  );
}

/** What is mailed to the email proved. */
function NotifyDialog({
  open,
  notify: current,
  onClose,
}: {
  open: boolean;
  notify: Notify;
  onClose: () => void;
}) {
  const client = useQueryClient();
  const [notify, setNotify] = useState(current);
  const save = useMutation({
    mutationFn: () => putAuthNotify(notify),
    onSuccess: () => {
      client.invalidateQueries({ queryKey: qk.me });
      onClose();
    },
  });
  useEffect(() => {
    if (!open) return;
    setNotify(current);
    save.reset();
    // oxlint-disable-next-line react-hooks/exhaustive-deps
  }, [open, current]);

  return (
    <Dialog
      open={open}
      onClose={onClose}
      title="Mail me about"
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button
            variant="solid"
            type="submit"
            form="notify"
            disabled={save.isPending}
          >
            Save
          </Button>
        </>
      }
    >
      <form
        id="notify"
        className="flex flex-col gap-2 text-sm"
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        {notices.map((n) => (
          <label key={n.key} className="flex items-center gap-2">
            <input
              type="checkbox"
              className="size-4"
              checked={notify[n.key]}
              onChange={(e) =>
                setNotify({ ...notify, [n.key]: e.target.checked })
              }
            />
            {n.label}
          </label>
        ))}
        {save.error ? (
          <p className="text-accent">{messageOf(save.error)}</p>
        ) : null}
      </form>
    </Dialog>
  );
}

/**
 * Every browser signed in as you, each with where it was last used from, to sign out there.
 */
export function Sessions() {
  const sessions = useQuery({
    queryKey: qk.sessions,
    queryFn: getAuthSessions,
  });
  const client = useQueryClient();
  const confirm = useConfirm();
  const [error, setError] = useState("");
  const list = sessions.data?.sessions ?? [];
  const others = list.filter((s) => !s.current).length;
  const elsewhere = useMutation({
    mutationFn: deleteAuthSessions,
    onSuccess: () => client.invalidateQueries({ queryKey: qk.sessions }),
    onError: (err) => setError(messageOf(err)),
  });

  return (
    <Panel title="Sessions" state={sessions} dummy={<DummyRows count={2} />}>
      <div className="flex flex-col gap-3">
        <p className="max-w-3xl text-sm text-muted">
          A browser stays signed in for thirty days from its last visit. These
          are the ones signed in as you, and where each was last used from.
          Changing your password signs out all but this one.
        </p>
        <ul
          aria-label="Sessions"
          className="flex flex-col divide-y divide-line rounded-lg border border-line bg-bg"
        >
          {list.map((s) => (
            <SessionRow key={s.id} session={s} />
          ))}
        </ul>
        {others > 0 ? (
          <div>
            <Button
              variant="danger"
              disabled={elsewhere.isPending}
              onClick={async () => {
                setError("");
                if (
                  await confirm({
                    title: "Sign out everywhere else?",
                    message: `${others === 1 ? "The other browser" : `The other ${others} browsers`} signed in as you ${others === 1 ? "is" : "are"} signed out. This one stays.`,
                    confirm: "Sign out everywhere else",
                    danger: true,
                  })
                ) {
                  elsewhere.mutate();
                }
              }}
            >
              Sign out everywhere else…
            </Button>
          </div>
        ) : null}
        {error ? <p className="text-sm text-accent">{error}</p> : null}
      </div>
    </Panel>
  );
}

function SessionRow({ session: s }: { session: SessionInfo }) {
  const client = useQueryClient();
  const confirm = useConfirm();
  const [error, setError] = useState("");
  const device = s.device || "A browser";
  const end = useMutation({
    mutationFn: () => deleteAuthSessionsById(s.id),
    onSuccess: () => {
      if (s.current) leaveFor("/login");
      else client.invalidateQueries({ queryKey: qk.sessions });
    },
    onError: (err) => setError(messageOf(err)),
  });

  return (
    <li className="flex flex-wrap items-center gap-x-3 gap-y-1 px-(--h-padding) py-2.5">
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
          <span className="text-sm font-medium">{device}</span>
          {s.current ? (
            <span className="rounded bg-fill px-1.5 py-0.5 text-xs">
              this browser
            </span>
          ) : null}
        </div>
        <p className="text-xs text-muted tabular-nums">
          {s.ip ? <span className="font-mono">{s.ip} · </span> : null}
          <span title={dateTime(s.lastSeen)}>used {ago(s.lastSeen)}</span>
          {" · "}
          <span title={dateTime(s.created)}>signed in {ago(s.created)}</span>
        </p>
        {/* What the device was guessed from, whole, scrolling rather than wrapping. */}
        {s.userAgent ? (
          <span className="scroll-thin block overflow-x-auto font-mono text-[11px] whitespace-nowrap text-muted">
            {s.userAgent}
          </span>
        ) : null}
        {error ? <p className="text-sm text-accent">{error}</p> : null}
      </div>
      <Button
        disabled={end.isPending}
        onClick={async () => {
          setError("");
          if (
            await confirm({
              title: s.current
                ? "Sign this browser out?"
                : `Sign out ${device}?`,
              message: s.current
                ? "This is the browser you are using: signing it out takes you to the sign-in."
                : `${device}, last used from ${s.ip || "an address not known"}, is signed out.`,
              confirm: "Sign out",
              danger: !s.current,
            })
          ) {
            end.mutate();
          }
        }}
      >
        Sign out…
      </Button>
    </li>
  );
}

/**
 * A new password, the current one first: being signed in is not knowing it, and that is what
 * keeps a borrowed browser from becoming a taken account.
 */
function PasswordDialog({
  open,
  onClose,
}: {
  open: boolean;
  onClose: () => void;
}) {
  const client = useQueryClient();
  const [current, setCurrent] = useState("");
  const [password, setPassword] = useState("");
  const [again, setAgain] = useState("");
  const [error, setError] = useState("");
  useEffect(() => {
    if (!open) return;
    setCurrent("");
    setPassword("");
    setAgain("");
    setError("");
  }, [open]);
  const save = useMutation({
    mutationFn: () => putAuthPassword({ current, password }),
    onSuccess: () => {
      client.invalidateQueries({ queryKey: qk.sessions });
      onClose();
    },
    onError: (err) => setError(messageOf(err)),
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    // Caught here because the server cannot: it gets one new password, not the two typed.
    if (password.length < PASSWORD_MIN) {
      setError(`A password is at least ${PASSWORD_MIN} characters.`);
      return;
    }
    if (password !== again) {
      setError("The two new passwords are not the same.");
      return;
    }
    setError("");
    save.mutate();
  };

  return (
    <Dialog
      open={open}
      onClose={onClose}
      title="Change password"
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button
            variant="solid"
            type="submit"
            form="password"
            disabled={save.isPending || !current || !password || !again}
          >
            Change
          </Button>
        </>
      }
    >
      <form id="password" className="flex flex-col gap-3" onSubmit={submit}>
        <Field label="Current password">
          <TextField
            data-autofocus
            type="password"
            autoComplete="current-password"
            className="w-full"
            value={current}
            onChange={(e) => setCurrent(e.target.value)}
          />
        </Field>
        <Field label="New password">
          <TextField
            type="password"
            autoComplete="new-password"
            className="w-full"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
        </Field>
        <Field label="New password again">
          <TextField
            type="password"
            autoComplete="new-password"
            className="w-full"
            value={again}
            onChange={(e) => setAgain(e.target.value)}
          />
        </Field>
        {error ? <p className="text-sm text-accent">{error}</p> : null}
      </form>
    </Dialog>
  );
}
