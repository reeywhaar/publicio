import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import {
  deleteUsersById,
  getAuthMe,
  getUsers,
  postUsersInvitations,
  postUsersReset,
} from "@app/api/actions";
import { qk } from "@app/api/keys";
import { messageOf } from "@app/api/transport";
import type { MadeLink, User } from "@app/api/types";
import { Button } from "@app/components/Button";
import { useConfirm } from "@app/components/Confirm";
import { CopyButton } from "@app/components/CopyButton";
import { Dialog } from "@app/components/Dialog";
import { DummyRows } from "@app/components/Dummy";
import { Panel } from "@app/components/Panel";
import { dateTime } from "@app/format";

/**
 * Who else signs in: each with a username and a password of their own, chosen from a link made
 * here and passed on by hand. Nobody has an address here until they add one themselves, so there
 * is nowhere to mail it.
 */
export function Users() {
  const users = useQuery({ queryKey: qk.users, queryFn: getUsers });
  const [made, setMade] = useState<MadeLink | null>(null);
  const invite = useMutation({
    mutationFn: postUsersInvitations,
    onSuccess: setMade,
  });
  const list = users.data?.users ?? [];

  return (
    <Panel title="Users" state={users} dummy={<DummyRows count={2} />}>
      <div className="flex flex-col gap-3">
        <div className="flex flex-wrap items-center gap-3">
          <p className="max-w-3xl flex-1 text-sm text-muted">
            Everybody here sees and does everything: the accounts, and every
            post. A post says who wrote it.
          </p>
          <Button
            className="ml-auto"
            disabled={invite.isPending}
            onClick={() => invite.mutate()}
          >
            Invite somebody…
          </Button>
        </div>
        {invite.error ? (
          <p className="text-sm text-accent">{messageOf(invite.error)}</p>
        ) : null}
        <ul className="flex flex-col divide-y divide-line rounded-lg border border-line bg-bg">
          {list.map((u) => (
            <UserRow key={u.id} user={u} onLink={setMade} />
          ))}
        </ul>
      </div>
      <LinkDialog made={made} onClose={() => setMade(null)} />
    </Panel>
  );
}

function UserRow({
  user: u,
  onLink,
}: {
  user: User;
  onLink: (made: MadeLink) => void;
}) {
  const client = useQueryClient();
  const confirm = useConfirm();
  const me = useQuery({
    queryKey: qk.me,
    queryFn: getAuthMe,
    staleTime: Infinity,
  });
  const [error, setError] = useState("");
  const self = me.data?.user.id === u.id;
  const reset = useMutation({
    mutationFn: () => postUsersReset(u.id),
    onSuccess: onLink,
    onError: (err) => setError(messageOf(err)),
  });
  const remove = useMutation({
    mutationFn: () => deleteUsersById(u.id),
    onSuccess: () => {
      if (self) window.location.assign("/login");
      else client.invalidateQueries({ queryKey: qk.users });
    },
    onError: (err) => setError(messageOf(err)),
  });

  return (
    <li className="flex flex-wrap items-center gap-x-3 gap-y-1 px-(--h-padding) py-2.5">
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <div className="flex flex-wrap items-baseline gap-x-2">
          <span className="text-sm font-medium break-all">{u.username}</span>
          {self ? (
            <span className="rounded bg-fill px-1.5 py-0.5 text-xs">you</span>
          ) : null}
        </div>
        <p className="text-xs text-muted">{u.email || "no email"}</p>
        {error ? <p className="text-sm text-accent">{error}</p> : null}
      </div>
      <div className="flex gap-2">
        {self ? null : (
          <Button
            disabled={reset.isPending}
            onClick={async () => {
              setError("");
              if (
                await confirm({
                  title: `A new password for ${u.username}?`,
                  message:
                    "A link to set a new password is made, for you to pass on. Nothing changes until it is used: their password works, and they stay signed in.",
                  confirm: "Make a link",
                })
              ) {
                reset.mutate();
              }
            }}
          >
            New password…
          </Button>
        )}
        <Button
          variant="danger"
          disabled={remove.isPending}
          onClick={async () => {
            setError("");
            if (
              await confirm({
                title: `Remove ${u.username}?`,
                message: self
                  ? "You are signed out, and cannot sign in again. Your posts stay."
                  : "They are signed out, and cannot sign in again. Their posts and the accounts they connected stay.",
                confirm: "Remove",
                danger: true,
              })
            ) {
              remove.mutate();
            }
          }}
        >
          Remove…
        </Button>
      </div>
    </li>
  );
}

/** A link made, to pass on by hand: in this answer, and nowhere else. */
function LinkDialog({
  made,
  onClose,
}: {
  made: MadeLink | null;
  onClose: () => void;
}) {
  return (
    <Dialog
      open={made !== null}
      onClose={onClose}
      title={
        made?.user ? `A new password for ${made.user.username}` : "Invitation"
      }
      footer={
        <Button variant="solid" onClick={onClose}>
          Done
        </Button>
      }
    >
      {made ? (
        <div className="flex flex-col gap-3 text-sm">
          <p>
            {made.user
              ? `Send it to ${made.user.username}. It opens a page to set a new password, which signs them out everywhere else.`
              : "Send it to whoever you are letting in. It opens a page to choose their username and password."}{" "}
            Copy it now: it is not shown again.
          </p>
          <div className="flex items-start gap-2 rounded-md bg-code-bg p-2">
            <code className="min-w-0 flex-1 font-mono text-xs break-all select-all">
              {made.link}
            </code>
            <CopyButton text={made.link} label="the link" />
          </div>
          <p className="text-xs text-muted">
            It works once, until {dateTime(made.expires)}.
          </p>
        </div>
      ) : null}
    </Dialog>
  );
}
