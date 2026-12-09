import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import {
  deleteAccountsById,
  getAccounts,
  getAuthMe,
  postAccountsCheck,
  postAccountsDisconnect,
} from "@app/api/actions";
import { qk } from "@app/api/keys";
import { messageOf } from "@app/api/transport";
import type { Account, AccountCheck } from "@app/api/types";
import { Button } from "@app/components/Button";
import { useConfirm } from "@app/components/Confirm";
import { Dialog } from "@app/components/Dialog";
import { DummyLines, DummyRows } from "@app/components/Dummy";
import { CheckIcon, CrossIcon } from "@app/components/icons/Icon";
import { Frame } from "@app/components/Frame";
import { Panel } from "@app/components/Panel";
import { ago, dateTime, until } from "@app/format";
import { leaveFor } from "@app/leave";
import { go } from "@app/islands/app/route";

/** Where connecting is started: the server sends the browser on to Instagram. */
const connectPath = "/oauth/instagram/start";

/**
 * The accounts posts go to: connected from here through Meta's sign-in, one or more at a time,
 * each saying whether it can be posted to now, and when its token runs out, if it does.
 */
export function Accounts() {
  const accounts = useQuery({ queryKey: qk.accounts, queryFn: getAccounts });
  const me = useQuery({
    queryKey: qk.me,
    queryFn: getAuthMe,
    staleTime: Infinity,
  });
  const [flash] = useState(() => {
    const q = new URLSearchParams(window.location.search);
    const connected = q.get("connected");
    if (connected) {
      const names = connected.split(",").map((n) => `@${n}`);
      return { good: true, text: `Connected ${names.join(", ")}.` };
    }
    const error = q.get("error");
    return error ? { good: false, text: error } : null;
  });
  // What the server said is shown once, and the address is left clean for a reload.
  useEffect(() => {
    if (window.location.search) go(window.location.pathname, true);
  }, []);

  const list = accounts.data?.accounts ?? [];
  const configured = me.data?.instagram ?? true;

  return (
    <Frame>
      <Panel title="Accounts" state={accounts} dummy={<DummyRows count={2} />}>
        <div className="flex flex-col gap-3">
          {flash ? (
            <p
              role="status"
              className={`rounded-md bg-fill p-3 text-sm ${flash.good ? "text-good" : "text-accent"}`}
            >
              {flash.text}
            </p>
          ) : null}
          <div className="flex flex-wrap items-center gap-3">
            <p className="max-w-3xl flex-1 text-sm text-muted">
              Instagram professional accounts, business or creator, connected
              through Meta's sign-in, with Instagram or Facebook. One sign-in
              can share several accounts. Each is shared by everybody who signs
              in here, and whoever connected it is mailed if it needs connecting
              again.
            </p>
            <Button
              variant="solid"
              className="ml-auto"
              disabled={!configured}
              onClick={() => leaveFor(connectPath)}
            >
              Connect Instagram
            </Button>
          </div>
          {!configured ? (
            <p className="text-sm text-warn">
              There is no Instagram app to connect through yet. Set{" "}
              <code className="font-mono text-xs">
                PUBLICIO_INSTAGRAM_APP_ID
              </code>
              ,{" "}
              <code className="font-mono text-xs">
                PUBLICIO_INSTAGRAM_APP_SECRET
              </code>{" "}
              and{" "}
              <code className="font-mono text-xs">
                PUBLICIO_INSTAGRAM_CONFIG_ID
              </code>
              , as docs/instagram.md says, with{" "}
              <code className="font-mono text-xs">
                {me.data?.publicUrl}/oauth/instagram/callback
              </code>{" "}
              as its redirect address.
            </p>
          ) : null}
          {list.length ? (
            <ul className="flex flex-col divide-y divide-line rounded-lg border border-line bg-bg">
              {list.map((a) => (
                <AccountRow key={a.id} account={a} />
              ))}
            </ul>
          ) : (
            <p className="text-sm text-muted">No accounts yet.</p>
          )}
        </div>
      </Panel>
    </Frame>
  );
}

const stateWords: Record<Account["state"], string> = {
  connected: "connected",
  expired: "its token ran out",
  broken: "Instagram stopped taking its token",
  disconnected: "disconnected",
};

function AccountRow({ account: a }: { account: Account }) {
  const client = useQueryClient();
  const confirm = useConfirm();
  const [error, setError] = useState("");
  const done = () => {
    client.invalidateQueries({ queryKey: qk.accounts });
    client.invalidateQueries({ queryKey: qk.posts });
  };
  const disconnect = useMutation({
    mutationFn: () => postAccountsDisconnect(a.id),
    onSuccess: done,
    onError: (err) => setError(messageOf(err)),
  });
  const remove = useMutation({
    mutationFn: () => deleteAccountsById(a.id),
    onSuccess: done,
    onError: (err) => setError(messageOf(err)),
  });
  const [checking, setChecking] = useState(false);
  const check = useMutation({
    mutationFn: () => postAccountsCheck(a.id),
    // The token may have been found dead, or the account renamed, in the trying.
    onSettled: () => client.invalidateQueries({ queryKey: qk.accounts }),
  });
  const ok = a.state === "connected";

  return (
    <li className="flex flex-wrap items-center gap-x-3 gap-y-2 px-(--h-padding) py-3">
      <span className="flex size-10 shrink-0 items-center justify-center overflow-hidden rounded-full bg-fill text-sm font-semibold text-muted">
        {a.picture ? (
          <img src={a.picture} alt="" className="size-full object-cover" />
        ) : (
          a.username.slice(0, 1).toUpperCase()
        )}
      </span>
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <div className="flex flex-wrap items-baseline gap-x-2">
          <span className="text-sm font-medium">@{a.username}</span>
          {a.name ? <span className="text-sm text-muted">{a.name}</span> : null}
          <span className={`text-xs ${ok ? "text-good" : "text-warn"}`}>
            {stateWords[a.state]}
          </span>
        </div>
        <p className="text-xs text-muted">
          Instagram
          {a.connected ? (
            <span title={dateTime(a.connected)}>
              {" · connected "}
              {ago(a.connected)}
              {a.connectedBy ? ` by ${a.connectedBy.username}` : ""}
            </span>
          ) : null}
          {ok && a.tokenExpires ? (
            <span title={dateTime(a.tokenExpires)}>
              {" · token runs out "}
              {until(a.tokenExpires)}
            </span>
          ) : null}
        </p>
        {a.problem ? <p className="text-xs text-warn">{a.problem}</p> : null}
        {error ? <p className="text-xs text-accent">{error}</p> : null}
      </div>
      <div className="flex flex-wrap gap-2">
        {!ok ? (
          <Button onClick={() => leaveFor(connectPath)}>Connect again</Button>
        ) : null}
        {a.state !== "disconnected" ? (
          <Button
            onClick={() => {
              setChecking(true);
              check.mutate();
            }}
          >
            Check
          </Button>
        ) : null}
        {a.state !== "disconnected" ? (
          <Button
            disabled={disconnect.isPending}
            onClick={async () => {
              setError("");
              if (
                await confirm({
                  title: `Disconnect @${a.username}?`,
                  message:
                    "publicio forgets its token. Its posts stay, and those queued fail at their time unless it is connected again first.",
                  confirm: "Disconnect",
                  danger: true,
                })
              ) {
                disconnect.mutate();
              }
            }}
          >
            Disconnect…
          </Button>
        ) : null}
        <Button
          variant="danger"
          disabled={remove.isPending}
          onClick={async () => {
            setError("");
            if (
              await confirm({
                title: `Remove @${a.username}?`,
                message:
                  "The account and every post of it are deleted from publicio: drafts, the queue, and the record of what was published. What is on Instagram stays there.",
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
      {checking ? (
        <CheckDialog
          account={a}
          pending={check.isPending}
          result={check.data}
          error={check.error}
          onAgain={() => check.mutate()}
          onClose={() => setChecking(false)}
        />
      ) : null}
    </li>
  );
}

/** How trying an account the way publishing would, short of publishing, went. */
function CheckDialog({
  account: a,
  pending,
  result,
  error,
  onAgain,
  onClose,
}: {
  account: Account;
  pending: boolean;
  result: AccountCheck | undefined;
  error: Error | null;
  onAgain: () => void;
  onClose: () => void;
}) {
  return (
    <Dialog
      open
      onClose={onClose}
      title={`Check @${a.username}`}
      footer={
        <>
          <Button disabled={pending} onClick={onAgain}>
            Check again
          </Button>
          <Button variant="solid" onClick={onClose}>
            Close
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3 text-sm">
        <p className="text-muted">
          Everything publishing takes, short of publishing: nothing appears on
          Instagram.
        </p>
        {pending ? (
          <DummyLines count={3} />
        ) : error ? (
          <p className="text-accent">{messageOf(error)}</p>
        ) : result ? (
          <ul className="flex flex-col gap-2">
            {result.steps.map((s) => (
              <li key={s.name} className="flex items-start gap-2">
                <span
                  className={`mt-0.5 shrink-0 ${s.ok ? "text-good" : "text-accent"}`}
                >
                  {s.ok ? <CheckIcon /> : <CrossIcon />}
                </span>
                <span>
                  <span className="font-medium">{s.name}.</span> {s.said}
                </span>
              </li>
            ))}
          </ul>
        ) : null}
      </div>
    </Dialog>
  );
}
