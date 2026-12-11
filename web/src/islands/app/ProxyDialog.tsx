import { useEffect, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import {
  getSettingsProxy,
  postSettingsProxyCheck,
  putSettingsProxy,
} from "@app/api/actions";
import { qk } from "@app/api/keys";
import { messageOf } from "@app/api/transport";
import { Button } from "@app/components/Button";
import { Dialog } from "@app/components/Dialog";
import { Field } from "@app/components/Field";
import { TextField } from "@app/components/TextField";

/** The proxio server requests to Instagram go through, for the whole instance. */
export function ProxyDialog({
  open,
  onClose,
}: {
  open: boolean;
  onClose: () => void;
}) {
  const client = useQueryClient();
  const proxy = useQuery({ queryKey: qk.proxy, queryFn: getSettingsProxy });
  const [form, setForm] = useState({ url: "", token: "" });
  const check = useMutation({ mutationFn: () => postSettingsProxyCheck(form) });
  const resetCheck = check.reset;

  // Filled from what is saved once per opening, so what is typed is not overwritten.
  const seeded = useRef(false);
  useEffect(() => {
    if (!open) seeded.current = false;
  }, [open]);
  useEffect(() => {
    if (!open || seeded.current || !proxy.data) return;
    seeded.current = true;
    setForm({ url: proxy.data.url, token: "" });
    resetCheck();
  }, [open, proxy.data, resetCheck]);

  const save = useMutation({
    mutationFn: () => putSettingsProxy(form),
    onSuccess: () => {
      client.invalidateQueries({ queryKey: qk.proxy });
      onClose();
    },
  });

  const set = (patch: Partial<typeof form>) => {
    setForm((current) => ({ ...current, ...patch }));
    check.reset();
    save.reset();
  };

  return (
    <Dialog
      open={open}
      onClose={onClose}
      title="Proxy"
      footer={
        <>
          <Button
            disabled={!form.url || check.isPending}
            onClick={() => check.mutate()}
          >
            {check.isPending ? "Checking…" : "Check"}
          </Button>
          <Button
            type="submit"
            form="proxy"
            variant="solid"
            disabled={!form.url || save.isPending}
          >
            {save.isPending ? "Saving…" : "Save"}
          </Button>
        </>
      }
    >
      <form
        id="proxy"
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          if (form.url) save.mutate();
        }}
      >
        <Field label="proxio address">
          <TextField
            data-autofocus
            className="w-full"
            placeholder="https://proxio.example.com"
            value={form.url}
            onChange={(e) => set({ url: e.target.value })}
          />
        </Field>
        <Field
          label="Token"
          hint={
            proxy.data?.tokenSet
              ? "Saved. Leave empty to keep it."
              : "Create one on the proxio server with: proxio token create publicio"
          }
        >
          <TextField
            type="password"
            className="w-full"
            autoComplete="off"
            data-1p-ignore=""
            data-lpignore="true"
            data-bwignore="true"
            value={form.token}
            onChange={(e) => set({ token: e.target.value })}
          />
        </Field>
        {check.isSuccess ? (
          <p className="text-sm text-good">
            Reached Instagram through the proxy.
          </p>
        ) : check.error ? (
          <p className="text-sm text-accent">{messageOf(check.error)}</p>
        ) : null}
        {save.error ? (
          <p className="text-sm text-accent">{messageOf(save.error)}</p>
        ) : null}
      </form>
    </Dialog>
  );
}
