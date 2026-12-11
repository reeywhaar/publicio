import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import {
  deleteSettingsProxy,
  deleteSettingsRelay,
  getSettingsProxy,
  getSettingsRelay,
} from "@app/api/actions";
import { qk } from "@app/api/keys";
import { messageOf } from "@app/api/transport";
import { Button } from "@app/components/Button";
import { useConfirm } from "@app/components/Confirm";
import { Frame } from "@app/components/Frame";
import { Panel } from "@app/components/Panel";
import { ProxyDialog } from "@app/islands/app/ProxyDialog";
import { RelayDialog, TestMailDialog } from "@app/islands/app/RelayDialog";
import { Tokens } from "@app/islands/app/Tokens";
import { Users } from "@app/islands/app/Users";
import { Sessions, You } from "@app/islands/app/You";

/**
 * Yours first: who you are and what you are mailed, where you are signed in, and your tokens.
 * Then the instance's, the same for every user: who signs in, where mail goes, and the proxy.
 */
export function Settings() {
  return (
    <Frame>
      <You />
      <Sessions />
      <Tokens />
      <p className="caps mt-4 border-t border-line pt-6 text-xs text-muted">
        Instance · for all users
      </p>
      <Users />
      <RelayPanel />
      <ProxyPanel />
    </Frame>
  );
}

function ProxyPanel() {
  const client = useQueryClient();
  const confirm = useConfirm();
  const proxy = useQuery({ queryKey: qk.proxy, queryFn: getSettingsProxy });
  const [editing, setEditing] = useState(false);
  const remove = useMutation({
    mutationFn: () => deleteSettingsProxy(),
    onSuccess: () => client.invalidateQueries({ queryKey: qk.proxy }),
  });
  const configured = proxy.data?.configured ?? false;

  return (
    <Panel title="Proxy" state={proxy}>
      <div className="flex flex-col gap-3">
        <p className="max-w-3xl text-sm text-muted">
          Send requests to Instagram through a{" "}
          <a
            href="https://github.com/reeywhaar/proxio"
            target="_blank"
            rel="noreferrer"
            className="underline underline-offset-2 hover:text-fg"
          >
            proxio
          </a>{" "}
          server, for when Instagram is blocked where publicio runs.
        </p>
        <p className="text-sm">
          {configured ? (
            <span className="font-mono text-xs">{proxy.data?.url}</span>
          ) : (
            <span className="text-muted">Not set up.</span>
          )}
        </p>
        <div className="flex flex-wrap items-center gap-2">
          <Button onClick={() => setEditing(true)}>
            {configured ? "Edit…" : "Set up…"}
          </Button>
          {configured ? (
            <Button
              variant="link"
              onClick={async () => {
                if (
                  await confirm({
                    title: "Remove the proxy?",
                    message: "Requests to Instagram will go out directly.",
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
          ) : null}
        </div>
        {remove.error ? (
          <p className="text-sm text-accent">{messageOf(remove.error)}</p>
        ) : null}
      </div>
      <ProxyDialog open={editing} onClose={() => setEditing(false)} />
    </Panel>
  );
}

function RelayPanel() {
  const client = useQueryClient();
  const confirm = useConfirm();
  const relay = useQuery({ queryKey: qk.relay, queryFn: getSettingsRelay });
  const [editing, setEditing] = useState(false);
  const [testing, setTesting] = useState(false);

  const remove = useMutation({
    mutationFn: () => deleteSettingsRelay(),
    onSuccess: () => {
      client.invalidateQueries({ queryKey: qk.relay });
      client.invalidateQueries({ queryKey: qk.me });
    },
  });
  const configured = relay.data?.configured ?? false;

  return (
    <Panel title="Mail relay" state={relay}>
      <div className="flex flex-col gap-3">
        <p className="max-w-3xl text-sm text-muted">
          publicio sends mail through your SMTP server: email confirmation
          codes, password resets and notifications. Without it, no mail is sent
          and users can&apos;t add an email.
        </p>
        <p className="text-sm">
          {configured ? (
            <>
              <span className="font-mono text-xs text-faint">
                {relay.data?.host}:{relay.data?.port}
              </span>{" "}
              · {relay.data?.security} · from {relay.data?.fromAddress}
            </>
          ) : (
            <span className="text-muted">Not set up.</span>
          )}
        </p>
        <div className="flex flex-wrap items-center gap-2">
          <Button onClick={() => setEditing(true)}>
            {configured ? "Edit…" : "Set up…"}
          </Button>
          {configured ? (
            <>
              <Button onClick={() => setTesting(true)}>Send a test…</Button>
              <Button
                variant="link"
                onClick={async () => {
                  if (
                    await confirm({
                      title: "Remove the mail relay?",
                      message:
                        "No mail will be sent: no password resets or notifications.",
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
            </>
          ) : null}
        </div>
        {remove.error ? (
          <p className="text-sm text-accent">{messageOf(remove.error)}</p>
        ) : null}
      </div>

      <RelayDialog
        open={editing}
        onClose={(saved) => {
          setEditing(false);
          if (saved) client.invalidateQueries({ queryKey: qk.me });
        }}
      />
      <TestMailDialog open={testing} onClose={() => setTesting(false)} />
    </Panel>
  );
}
