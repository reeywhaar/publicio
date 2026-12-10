import { messageOf } from "@app/api/transport";
import type { Check } from "@app/api/types";
import { Button } from "@app/components/Button";
import { Dialog } from "@app/components/Dialog";
import { DummyLines } from "@app/components/Dummy";
import { CheckIcon, CrossIcon } from "@app/components/icons/Icon";

/**
 * How trying something the way publishing would, short of publishing, went: each step, up to the
 * first that failed, in Instagram's words where they are its.
 */
export function CheckDialog({
  title,
  pending,
  result,
  error,
  onAgain,
  onClose,
}: {
  title: string;
  pending: boolean;
  result: Check | undefined;
  error: Error | null;
  onAgain: () => void;
  onClose: () => void;
}) {
  return (
    <Dialog
      open
      onClose={onClose}
      title={title}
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
