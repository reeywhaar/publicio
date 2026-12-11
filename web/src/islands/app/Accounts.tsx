import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import {
  deleteAccountsById,
  getAccounts,
  getAuthMe,
  postAccountsCheck,
} from "@app/api/actions";
import { qk } from "@app/api/keys";
import { messageOf } from "@app/api/transport";
import type { Account } from "@app/api/types";
import { Button } from "@app/components/Button";
import { CheckDialog } from "@app/components/CheckDialog";
import { useConfirm } from "@app/components/Confirm";
import { DummyRows } from "@app/components/Dummy";
import { MoreIcon } from "@app/components/icons/Icon";
import { Menu } from "@app/components/Menu";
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
          <div className="flex items-start gap-3">
            <p className="max-w-3xl flex-1 text-sm text-muted">
              Business or creator Instagram accounts to post to. You can connect
              several at once.
            </p>
            <Button
              variant="solid"
              className="ml-auto shrink-0"
              disabled={!configured}
              onClick={() => leaveFor(connectPath)}
            >
              Connect Instagram
            </Button>
          </div>
          {!configured ? (
            <p className="text-sm text-warn">
              Instagram isn't set up. Set{" "}
              <code className="font-mono text-xs whitespace-nowrap">
                PUBLICIO_INSTAGRAM_APP_ID
              </code>
              ,{" "}
              <code className="font-mono text-xs whitespace-nowrap">
                PUBLICIO_INSTAGRAM_APP_SECRET
              </code>{" "}
              and{" "}
              <code className="font-mono text-xs whitespace-nowrap">
                PUBLICIO_INSTAGRAM_CONFIG_ID
              </code>{" "}
              (see docs/instagram.md) and use{" "}
              <code className="font-mono text-xs break-all">
                {me.data?.publicUrl}/oauth/instagram/callback
              </code>{" "}
              as the redirect URL.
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

/** What is wrong with an account that cannot be posted to; nothing is said of one that can. */
const trouble: Record<Account["state"], string> = {
  connected: "",
  expired: "token expired",
  broken: "needs reconnecting",
};

function AccountRow({ account: a }: { account: Account }) {
  const client = useQueryClient();
  const confirm = useConfirm();
  const [error, setError] = useState("");
  const done = () => {
    client.invalidateQueries({ queryKey: qk.accounts });
    client.invalidateQueries({ queryKey: qk.posts });
  };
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

  const askRemove = async () => {
    setError("");
    if (
      await confirm({
        title: `Remove @${a.username}?`,
        message:
          "Deletes the account and all its posts from publicio, including drafts and scheduled posts. Posts already on Instagram stay there.",
        confirm: "Remove",
        danger: true,
      })
    ) {
      remove.mutate();
    }
  };
  // The same few, as buttons where there is room and in a menu where there is not.
  const actions: {
    label: string;
    run: () => void;
    disabled?: boolean;
    danger?: boolean;
  }[] = [
    ...(!ok
      ? [{ label: "Connect again", run: () => leaveFor(connectPath) }]
      : []),
    {
      label: "Check",
      run: () => {
        setChecking(true);
        check.mutate();
      },
    },
    {
      label: "Remove…",
      run: () => void askRemove(),
      disabled: remove.isPending,
      danger: true,
    },
  ];

  return (
    <li className="flex flex-wrap items-center gap-x-3 gap-y-2 px-(--h-padding) py-3">
      <span className="flex size-10 shrink-0 items-center justify-center overflow-hidden rounded-full bg-fill text-sm font-semibold text-muted">
        {a.picture ? (
          <img src={a.picture} alt="" className="size-full object-cover" />
        ) : (
          a.username.slice(0, 1).toUpperCase()
        )}
      </span>
      <div className="flex min-w-0 flex-1 flex-col gap-0.5 sm:basis-56">
        <div className="flex flex-wrap items-baseline gap-x-2">
          <span className="text-sm font-medium">@{a.username}</span>
          {a.name ? <span className="text-sm text-muted">{a.name}</span> : null}
          {ok ? null : (
            <span className="text-xs text-warn">{trouble[a.state]}</span>
          )}
        </div>
        <p className="text-xs text-muted">
          Instagram
          {a.connected ? (
            <span title={dateTime(a.connected)}>
              {" · connected "}
              {ago(a.connected)}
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
      {/* On a phone, one line: the account, and what can be done with it behind dots. */}
      <div className="shrink-0 sm:hidden">
        <Menu
          label={`Actions for @${a.username}`}
          width="w-48"
          trigger={() => <MoreIcon />}
        >
          {(close) => (
            <div className="flex flex-col p-1 text-sm">
              {actions.map((x) => (
                <button
                  key={x.label}
                  type="button"
                  disabled={x.disabled}
                  onClick={() => {
                    close();
                    x.run();
                  }}
                  className={`rounded-md px-3 py-2 text-left hover:bg-fill disabled:opacity-50 ${x.danger ? "text-accent" : ""}`}
                >
                  {x.label}
                </button>
              ))}
            </div>
          )}
        </Menu>
      </div>
      <div className="ml-auto hidden flex-wrap gap-2 sm:flex">
        {actions.map((x) => (
          <Button
            key={x.label}
            variant={x.danger ? "danger" : undefined}
            disabled={x.disabled}
            onClick={x.run}
          >
            {x.label}
          </Button>
        ))}
      </div>
      {checking ? (
        <CheckDialog
          title={`Check @${a.username}`}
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
