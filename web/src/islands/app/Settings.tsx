import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { deleteSettingsRelay, getSettingsRelay } from "@app/api/actions";
import { qk } from "@app/api/keys";
import { messageOf } from "@app/api/transport";
import { Button } from "@app/components/Button";
import { useConfirm } from "@app/components/Confirm";
import { Frame } from "@app/components/Frame";
import { Panel } from "@app/components/Panel";
import { RelayDialog, TestMailDialog } from "@app/islands/app/RelayDialog";
import { Tokens } from "@app/islands/app/Tokens";
import { Users } from "@app/islands/app/Users";
import { Sessions, You } from "@app/islands/app/You";

/**
 * How this instance is set up: who you are and what you are mailed, who else signs in, where
 * mail goes, what scripts and agents use, and every browser signed in as you.
 */
export function Settings() {
  return (
    <Frame>
      <You />
      <Users />
      <RelayPanel />
      <Tokens />
      <Sessions />
    </Frame>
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
                Forget it…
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
