import { useEffect, useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import {
  deleteAuthTokensById,
  getAuthTokens,
  postAuthAgentAccess,
  postAuthTokensByIdExtend,
} from "@app/api/actions";
import { qk } from "@app/api/keys";
import { messageOf } from "@app/api/transport";
import type { Scope, Token } from "@app/api/types";
import { copy } from "@app/clipboard";
import { Button } from "@app/components/Button";
import { CopyButton } from "@app/components/CopyButton";
import { Dialog } from "@app/components/Dialog";
import { Group } from "@app/components/Field";
import { KeyIcon } from "@app/components/icons/Icon";
import { Menu } from "@app/components/Menu";
import { Segmented } from "@app/components/Segmented";
import { Link } from "@app/islands/app/Link";
import { paths } from "@app/islands/app/route";

const scopes: { value: Scope; label: string }[] = [
  { value: "write", label: "Read and write" },
  { value: "read", label: "Read" },
];

/** How long is left, in hours and minutes: "25m", "1h 26m", and "0m" once out. */
export function left(ends: number, now: number): string {
  const mins = Math.max(0, Math.floor((ends - now) / 60));
  return mins >= 60 ? `${Math.floor(mins / 60)}h ${mins % 60}m` : `${mins}m`;
}

/** The clock a countdown runs on, ticking every few seconds while it is shown. */
function useNow(running: boolean): number {
  const [now, setNow] = useState(() => Date.now() / 1000);
  useEffect(() => {
    if (!running) return;
    setNow(Date.now() / 1000);
    const tick = window.setInterval(() => setNow(Date.now() / 1000), 5000);
    return () => window.clearInterval(tick);
  }, [running]);
  return now;
}

/** The agents let in, whose tokens still work. */
function useAgents() {
  const tokens = useQuery({
    queryKey: qk.tokens,
    queryFn: getAuthTokens,
    // An agent's token runs out by itself, and another browser may let one in.
    refetchInterval: 60_000,
  });
  return {
    tokens,
    agents: (tokens.data?.tokens ?? []).filter(
      (t) => t.temporary && !t.expired,
    ),
  };
}

/**
 * Agent access, in the bar at the top of every page: the agents let in now, each with how long it
 * has, more time and a way out, and a new link to let another in. Where an agent is let in from is
 * wherever somebody is working, not a page of settings.
 */
export function AgentAccessMenu() {
  const { agents } = useAgents();
  const [making, setMaking] = useState(false);

  return (
    <>
      <Menu
        label="Agent access"
        trigger={() => (
          <>
            <KeyIcon />
            <span className="hidden sm:inline">Agent access</span>
            {agents.length ? (
              <span className="rounded-full bg-brand px-1.5 text-xs text-brand-ink tabular-nums">
                {agents.length}
              </span>
            ) : null}
          </>
        )}
      >
        {(close) => (
          <AgentList
            agents={agents}
            onNew={() => {
              close();
              setMaking(true);
            }}
            onSettings={close}
          />
        )}
      </Menu>
      <AgentAccessDialog open={making} onClose={() => setMaking(false)} />
    </>
  );
}

function AgentList({
  agents,
  onNew,
  onSettings,
}: {
  agents: Token[];
  onNew: () => void;
  onSettings: () => void;
}) {
  const now = useNow(true);
  return (
    <div className="flex flex-col">
      <div className="px-3 pt-3 pb-2">
        <p className="text-sm font-medium">Agent access</p>
        <p className="text-xs text-muted">
          {agents.length
            ? "Agents let in, and how long each has left."
            : "No agent has access now."}
        </p>
      </div>
      {agents.length ? (
        <ul className="flex max-h-72 flex-col divide-y divide-line overflow-y-auto border-y border-line">
          {agents.map((t) => (
            <AgentRow key={t.id} token={t} now={now} />
          ))}
        </ul>
      ) : null}
      <div className="flex items-center gap-2 p-2">
        <Button variant="solid" onClick={onNew}>
          New link…
        </Button>
        <span className="flex-1" />
        <Link
          href={paths.settings}
          onClick={onSettings}
          className="px-1 text-xs text-muted underline-offset-2 hover:text-fg hover:underline"
        >
          All tokens
        </Link>
      </div>
    </div>
  );
}

function AgentRow({ token: t, now }: { token: Token; now: number }) {
  const client = useQueryClient();
  const done = () => client.invalidateQueries({ queryKey: qk.tokens });
  const extend = useMutation({
    mutationFn: () => postAuthTokensByIdExtend(t.id),
    onSuccess: done,
  });
  // Not asked: whoever let it in is the one pressing, and a new link is a press away.
  const revoke = useMutation({
    mutationFn: () => deleteAuthTokensById(t.id),
    onSuccess: done,
  });
  const error = extend.error ?? revoke.error;

  return (
    <li className="flex flex-col gap-1 px-3 py-2">
      <div className="flex items-center gap-2">
        <div className="flex min-w-0 flex-1 flex-col">
          <span className="truncate text-sm">{t.name}</span>
          <span className="text-xs text-muted tabular-nums">
            {t.scope === "write" ? "reads and writes" : "reads"} ·{" "}
            {left(t.expires, now)} left
          </span>
        </div>
        <Button
          disabled={extend.isPending}
          onClick={() => extend.mutate()}
          title="Thirty more minutes"
        >
          +30 min
        </Button>
        <Button
          variant="danger"
          disabled={revoke.isPending}
          onClick={() => revoke.mutate()}
        >
          Revoke
        </Button>
      </div>
      {error ? <p className="text-xs text-accent">{messageOf(error)}</p> : null}
    </li>
  );
}

/**
 * Letting an agent in: a link to paste into one, opening a page that tells it what publicio is,
 * how to use its API, and the token to do it with. All it asks is whether the agent writes. The
 * page shows the token for five minutes and the token works for thirty, which the countdown says,
 * with more time a press away.
 */
export function AgentAccessDialog({
  open,
  onClose,
}: {
  open: boolean;
  onClose: () => void;
}) {
  const client = useQueryClient();
  const [scope, setScope] = useState<Scope>("write");
  const make = useMutation({
    mutationFn: () => postAuthAgentAccess({ scope }),
    onSuccess: () => client.invalidateQueries({ queryKey: qk.tokens }),
  });
  // Every opening asks afresh: what a link shows cannot be shown again.
  useEffect(() => {
    if (!open) return;
    setScope("write");
    make.reset();
    // make is a new object each render, and its reset is not.
    // oxlint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);
  const link = make.data;

  // The token as the list has it, so +30 min shows here as it is pressed.
  const { tokens } = useAgents();
  const live = tokens.data?.tokens.find((t) => t.id === link?.token.id);
  const ends = live?.expires ?? link?.token.expires ?? 0;
  const now = useNow(open && !!link);
  const extend = useMutation({
    mutationFn: () => postAuthTokensByIdExtend(link!.token.id),
    onSuccess: () => client.invalidateQueries({ queryKey: qk.tokens }),
  });
  const revoke = useMutation({
    mutationFn: () => deleteAuthTokensById(link!.token.id),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: qk.tokens });
      onClose();
    },
  });

  return (
    <Dialog
      open={open}
      onClose={onClose}
      title="Agent access"
      footer={
        link ? (
          <>
            <Button
              variant="danger"
              disabled={revoke.isPending}
              onClick={() => revoke.mutate()}
            >
              Revoke
            </Button>
            <span className="flex-1" />
            {/* What the dialog is for, in one press: copied, and out of the way of the paste.
                Closed only once the copy has taken, or there would be nothing to paste. */}
            <Button
              variant="solid"
              onClick={async () => {
                if (await copy(link.url)) onClose();
              }}
            >
              Copy &amp; close
            </Button>
          </>
        ) : (
          <>
            <Button onClick={onClose}>Cancel</Button>
            <Button
              variant="solid"
              type="submit"
              form="agent-access"
              disabled={make.isPending}
            >
              {make.isPending ? "Making…" : "Make link"}
            </Button>
          </>
        )
      }
    >
      {link ? (
        <div className="flex flex-col gap-3 text-sm">
          <p>
            Paste it into an agent. It opens a page saying what publicio is and
            how to write and queue posts through its API, with a token that{" "}
            {link.token.scope === "write" ? "reads and writes" : "reads"}.
          </p>
          <div className="flex items-start gap-2 rounded-md bg-code-bg p-2">
            {/* A link, so the page can be looked at before it is handed over. */}
            <a
              href={link.url}
              target="_blank"
              rel="noreferrer"
              className="min-w-0 flex-1 font-mono text-xs break-all underline-offset-2 hover:underline"
            >
              {link.url}
            </a>
            <CopyButton text={link.url} label="the link" />
          </div>
          <div className="flex flex-wrap items-center gap-2 text-xs text-muted tabular-nums">
            <span>
              The token works {left(ends, now)} more; the link shows it for{" "}
              {left(link.linkEnds, now)}.
            </span>
            <Button disabled={extend.isPending} onClick={() => extend.mutate()}>
              +30 min
            </Button>
          </div>
        </div>
      ) : (
        <form
          id="agent-access"
          className="flex flex-col gap-3"
          onSubmit={(e: FormEvent) => {
            e.preventDefault();
            make.mutate();
          }}
        >
          <p className="text-sm">
            A link to paste into an agent: a page saying what publicio is and
            how to use its API, with a token. The page shows the token for five
            minutes; the token works for thirty, and more if you give it more.
          </p>
          <Group
            label="Can"
            hint="Read takes every GET. Read and write also uploads pictures and writes, queues, changes and deletes posts."
          >
            <Segmented
              label="Can"
              value={scope}
              options={scopes}
              onChange={setScope}
            />
          </Group>
        </form>
      )}
      {make.error || extend.error || revoke.error ? (
        <p className="text-sm text-accent">
          {messageOf(make.error ?? extend.error ?? revoke.error)}
        </p>
      ) : null}
    </Dialog>
  );
}
