import { useEffect, useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";

import { postAuthEmail, postAuthEmailConfirm } from "@app/api/actions";
import { qk } from "@app/api/keys";
import { messageOf } from "@app/api/transport";
import { Button } from "@app/components/Button";
import { Dialog } from "@app/components/Dialog";
import { Field } from "@app/components/Field";
import { TextField } from "@app/components/TextField";

/**
 * Proving an address before it becomes the one mail to this user goes to.
 *
 * Two steps in one dialog, because they are one errand: an address nobody has proved they read is
 * worse than none, so until the code comes back the user has no address at all, not a
 * provisional one. A flow abandoned at any point leaves what was there.
 */
export function EmailDialog({
  open,
  current,
  onClose,
}: {
  open: boolean;
  /** The address on file, so the field can say whether this is a change. */
  current: string;
  onClose: () => void;
}) {
  const client = useQueryClient();
  const [email, setEmail] = useState("");
  const [code, setCode] = useState("");
  const [waiting, setWaiting] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!open) return;
    setEmail("");
    setCode("");
    setWaiting(false);
    setError("");
  }, [open]);

  const start = useMutation({
    mutationFn: () => postAuthEmail({ email: email.trim() }),
    onSuccess: () => {
      setWaiting(true);
      setError("");
    },
    onError: (err) => setError(messageOf(err)),
  });

  const confirm = useMutation({
    mutationFn: () => postAuthEmailConfirm({ code }),
    onSuccess: () => {
      client.invalidateQueries({ queryKey: qk.me });
      client.invalidateQueries({ queryKey: qk.users });
      onClose();
    },
    onError: (err) => setError(messageOf(err)),
  });

  return (
    <Dialog
      open={open}
      onClose={onClose}
      title={waiting ? "Enter the code" : "Email"}
      footer={
        <>
          {waiting ? (
            <Button
              onClick={() => setWaiting(false)}
              disabled={start.isPending || confirm.isPending}
            >
              Start again
            </Button>
          ) : null}
          <Button
            type="submit"
            form="email"
            variant="solid"
            disabled={
              waiting
                ? !code.trim() || confirm.isPending
                : !email.trim() || start.isPending
            }
          >
            {waiting ? "Confirm" : "Send a code"}
          </Button>
        </>
      }
    >
      <form
        id="email"
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          if (waiting) confirm.mutate();
          else start.mutate();
        }}
      >
        {waiting ? (
          <>
            <p className="text-sm text-muted">
              A code is on its way to {email.trim()}. The address is not yours
              here until the code comes back; it works for fifteen minutes.
            </p>
            <Field label="The code from the mail">
              <TextField
                data-autofocus
                className="w-full"
                autoComplete="one-time-code"
                value={code}
                onChange={(e) => setCode(e.target.value)}
              />
            </Field>
          </>
        ) : (
          <Field
            label={current ? "A different address" : "Your address"}
            hint="Where a link goes when you forget your password, and what you choose to be told below."
          >
            <TextField
              type="email"
              data-autofocus
              className="w-full"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />
          </Field>
        )}
        {error ? <p className="text-sm text-accent">{error}</p> : null}
      </form>
    </Dialog>
  );
}
