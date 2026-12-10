import {
  useEffect,
  useRef,
  useState,
  type FormEvent,
  type MouseEvent,
  type ReactNode,
} from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import {
  deletePostsById,
  getAccounts,
  getPlatforms,
  getPostsById,
  postMedia,
  postPosts,
  postPostsCheck,
  putPostsById,
  putPostsByIdTags,
} from "@app/api/actions";
import { qk } from "@app/api/keys";
import { ApiError, messageOf } from "@app/api/transport";
import type {
  Account,
  Limits,
  Media,
  Platform,
  Post,
  PostInput,
  UserTag,
} from "@app/api/types";
import { Button } from "@app/components/Button";
import { CheckDialog } from "@app/components/CheckDialog";
import { useConfirm } from "@app/components/Confirm";
import { CopyButton } from "@app/components/CopyButton";
import { Dialog } from "@app/components/Dialog";
import { DummyLines } from "@app/components/Dummy";
import { Field, Group } from "@app/components/Field";
import { GripIcon, CrossIcon, ExternalIcon } from "@app/components/icons/Icon";
import { Segmented } from "@app/components/Segmented";
import { Select } from "@app/components/Select";
import { fieldLook, TextField } from "@app/components/TextField";
import { fromLocalInput, toLocalInput, when as whenWords } from "@app/format";
import { paths, type Open, type Tab, type Tag } from "@app/islands/app/route";
import { TagLink } from "@app/islands/app/TagLink";
import { counts, cropTo, fromCut, ratio, shape, toCut } from "@app/rules";
import { tagsOf, tagsText, usernamesOf } from "@app/tags";

/**
 * A post, in a dialog over the list: written, or looked at once it is out. Nothing is kept until
 * Save, and leaving with changes asks first.
 */
export function PostEditor({
  open,
  tab,
  tag,
  onClose,
  onSaved,
}: {
  open: Open;
  /** The list it is open over, for its tags to lead back to. */
  tab: Tab;
  /** The tag that list is of, which a new post starts with: it is written to go with them. */
  tag: Tag;
  onClose: () => void;
  onSaved: (post: Post) => void;
}) {
  const id = open !== null && open !== "new" ? open : null;
  // Read again while it is open, and on coming back to the window: an agent or another tab may
  // change it meanwhile, which the header says.
  const post = useQuery({
    queryKey: qk.post(id ?? ""),
    queryFn: () => getPostsById(id ?? ""),
    enabled: id !== null,
    refetchInterval: id !== null ? 10_000 : false,
  });
  const latest = post.data?.post;
  // The post as it was opened, or last reloaded: what is edited, whatever it has become since.
  const [base, setBase] = useState<Post | undefined>(undefined);
  if (latest && latest.id === id && base?.id !== id) setBase(latest);
  const opened = base?.id === id ? base : undefined;
  const gone =
    !!opened && post.error instanceof ApiError && post.error.status === 404;
  const accounts = useQuery({ queryKey: qk.accounts, queryFn: getAccounts });
  const platforms = useQuery({ queryKey: qk.platforms, queryFn: getPlatforms });

  // Closed, it forgets what it was opened as: opened again, it is the post as it is then.
  if (open === null) {
    if (base) setBase(undefined);
    return null;
  }
  const loading =
    (id !== null && !opened && post.isPending) ||
    accounts.isPending ||
    platforms.isPending;
  // Only a post never read: one read already stays in the editor through a failed reading again.
  const failed =
    (id !== null && !opened && post.isError) ||
    accounts.isError ||
    platforms.isError;
  if (loading || failed) {
    return (
      <Dialog open onClose={onClose} title="Post" wide>
        {failed ? (
          <p className="text-sm text-accent">
            {id !== null && post.isError
              ? messageOf(post.error)
              : "What the post needs could not be read."}
          </p>
        ) : (
          <DummyLines count={4} />
        )}
      </Dialog>
    );
  }
  if (
    opened &&
    (opened.status === "published" || opened.status === "publishing")
  ) {
    // Only looked at, so as it is now rather than as it was opened.
    const shown = latest ?? opened;
    const limits = platforms.data?.platforms.find(
      (p) => p.id === shown.account.platform,
    )?.limits[shown.kind];
    return (
      <PostView post={shown} limits={limits} tab={tab} onClose={onClose} />
    );
  }
  return (
    <Editor
      key={opened ? `${opened.id}-${opened.version}` : "new"}
      post={opened}
      latest={latest}
      gone={gone}
      onReload={() => setBase(latest)}
      tag={tag}
      accounts={accounts.data?.accounts ?? []}
      platforms={platforms.data?.platforms ?? []}
      onClose={onClose}
      onSaved={onSaved}
    />
  );
}

/** When a post goes: kept as a draft, published at once, or at a time. */
type When = "draft" | "now" | "later";

/** A picture in the editor: uploaded, on its way, or refused. */
type Pic = {
  key: string;
  media?: Media;
  alt: string;
  people: UserTag[];
  preview?: string;
  name?: string;
  error?: string;
};

let picKeys = 0;
const nextKey = () => `pic-${++picKeys}`;

/** The next hour but one, on the hour: a time to schedule for that is not already gone. */
function soon(): number {
  const d = new Date();
  d.setHours(d.getHours() + 2, 0, 0, 0);
  return Math.floor(d.getTime() / 1000);
}

function Editor({
  post,
  latest,
  gone,
  onReload,
  tag,
  accounts,
  platforms,
  onClose,
  onSaved,
}: {
  /** The post as it was opened. */
  post: Post | undefined;
  /** The post as it is now, which may have been changed elsewhere since. */
  latest: Post | undefined;
  /** Whether it was deleted elsewhere since. */
  gone: boolean;
  /** Opens the post again as it is now. */
  onReload: () => void;
  tag: Tag;
  accounts: Account[];
  platforms: Platform[];
  onClose: () => void;
  onSaved: (post: Post) => void;
}) {
  const client = useQueryClient();
  const confirm = useConfirm();
  const usable = accounts.find((a) => a.state === "connected") ?? accounts[0];
  const [account, setAccount] = useState(post?.account.id ?? usable?.id ?? 0);
  const [kind, setKind] = useState(post?.kind ?? "post");
  const [caption, setCaption] = useState(post?.caption ?? "");
  const [collaborators, setCollaborators] = useState(
    post?.collaborators.join(", ") ?? "",
  );
  const [location, setLocation] = useState(post?.location ?? "");
  const [ai, setAI] = useState(post?.aiGenerated ?? false);
  const [tags, setTags] = useState(() =>
    tagsText(post?.tags ?? (tag ? [tag] : [])),
  );
  const [pics, setPics] = useState<Pic[]>(
    () =>
      post?.media.map((m) => ({
        key: nextKey(),
        media: m,
        alt: m.alt,
        people: m.people,
      })) ?? [],
  );
  const [when, setWhen] = useState<When>(() => {
    if (!post) return "later";
    if (post.status === "draft") return "draft";
    const ahead = post.publishAt > Date.now() / 1000 + 60;
    return post.status === "queued" && ahead ? "later" : "now";
  });
  const [at, setAt] = useState(() =>
    toLocalInput(
      post && post.publishAt > Date.now() / 1000 ? post.publishAt : soon(),
    ),
  );
  const [error, setError] = useState("");
  const [problems, setProblems] = useState<string[]>([]);
  const dirty = useRef(false);
  const touch = () => {
    dirty.current = true;
    setError("");
    setProblems([]);
  };

  const chosen = accounts.find((a) => a.id === account);
  const platform = platforms.find(
    (p) => p.id === (chosen?.platform ?? "instagram"),
  );
  const limits = platform?.limits[kind];
  const uploading = pics.some((p) => !p.media && !p.error);

  // Entered and left once for every element a drag crosses: counted, so the highlight goes when
  // the drag leaves the form rather than when it moves onto a field inside it.
  const depth = useRef(0);
  const [dragging, setDragging] = useState(false);

  // Each preview is the browser's until it is let go.
  const previews = useRef<string[]>([]);
  useEffect(() => () => previews.current.forEach(URL.revokeObjectURL), []);

  const add = async (files: File[]) => {
    if (!files.length) return;
    touch();
    const added = files.map((f) => {
      const preview = URL.createObjectURL(f);
      previews.current.push(preview);
      return {
        file: f,
        pic: { key: nextKey(), alt: "", people: [], preview, name: f.name },
      };
    });
    setPics((list) => [...list, ...added.map((a) => a.pic)]);
    // One at a time, in the order chosen: a phone's uplink is shared by all of them anyway.
    for (const { file, pic } of added) {
      try {
        const { media } = await postMedia(file);
        setPics((list) =>
          list.map((p) => (p.key === pic.key ? { ...p, media } : p)),
        );
      } catch (err) {
        setPics((list) =>
          list.map((p) =>
            p.key === pic.key ? { ...p, error: messageOf(err) } : p,
          ),
        );
      }
    }
  };

  const move = (from: number, to: number) => {
    touch();
    setPics((list) => {
      const next = [...list];
      const [p] = next.splice(from, 1);
      next.splice(to, 0, p!);
      return next;
    });
  };

  const input = (): PostInput => ({
    account,
    kind,
    caption,
    status: when === "draft" ? "draft" : "queued",
    publishAt: when === "later" ? (fromLocalInput(at) ?? 0) : 0,
    media: pics.flatMap((p) =>
      p.media ? [{ id: p.media.id, alt: p.alt.trim(), people: p.people }] : [],
    ),
    tags: tagsOf(tags),
    collaborators: usernamesOf(collaborators),
    location: location.trim(),
    aiGenerated: ai,
  });

  // Saved over what it was opened as; forced, over whatever it has become since.
  const [conflict, setConflict] = useState(false);
  // Why a save did not go through is at the foot of a form taller than the window: it is brought
  // into view, beside the button that was pressed, rather than left below it.
  const outcome = useRef<HTMLDivElement>(null);
  const save = useMutation({
    mutationFn: (force: boolean) =>
      post
        ? putPostsById(post.id, {
            ...input(),
            version: force ? undefined : post.version,
          })
        : postPosts(input()),
    onSuccess: ({ post: saved }) => {
      dirty.current = false;
      client.invalidateQueries({ queryKey: qk.posts });
      onSaved(saved);
    },
    onError: (err) => {
      if (err instanceof ApiError && err.code === "changed") {
        setConflict(true);
        if (post) client.invalidateQueries({ queryKey: qk.post(post.id) });
        return;
      }
      setError(messageOf(err));
      setProblems(err instanceof ApiError ? err.problems : []);
    },
  });

  useEffect(() => {
    if (conflict || error) {
      outcome.current?.scrollIntoView?.({
        block: "nearest",
        behavior: "smooth",
      });
    }
  }, [conflict, error]);

  const reload = async () => {
    if (
      !dirty.current ||
      (await confirm({
        title: "Reload, and lose your changes?",
        message: "What was changed here is not kept.",
        confirm: "Reload",
        danger: true,
      }))
    ) {
      onReload();
    }
  };
  // What the header says of the post having been changed elsewhere since it was opened.
  const notice = gone ? (
    "Deleted elsewhere."
  ) : post && latest && latest.version !== post.version ? (
    <>
      {latest.status === "published"
        ? "Published meanwhile."
        : latest.status === "publishing"
          ? "Being published now."
          : "Content changed."}{" "}
      <button
        type="button"
        className="underline underline-offset-2 hover:text-fg"
        onClick={reload}
      >
        Reload
      </button>
    </>
  ) : null;

  // What Instagram makes of the post as it is here, saved or not, published never.
  const [checking, setChecking] = useState(false);
  const check = useMutation({ mutationFn: () => postPostsCheck(input()) });

  const remove = useMutation({
    mutationFn: () => deletePostsById(post?.id ?? ""),
    onSuccess: () => {
      dirty.current = false;
      client.invalidateQueries({ queryKey: qk.posts });
      onClose();
    },
    onError: (err) => setError(messageOf(err)),
  });

  const leave = async () => {
    if (
      !dirty.current ||
      (await confirm({
        title: "Leave without saving?",
        message: "What was changed here is not kept.",
        confirm: "Leave",
        danger: true,
      }))
    ) {
      onClose();
    }
  };

  const askDelete = async () => {
    if (
      post &&
      (await confirm({
        title: "Delete this post?",
        message:
          post.status === "queued"
            ? "It is taken out of the queue and is not published."
            : "It is deleted from publicio.",
        confirm: "Delete",
        danger: true,
      }))
    ) {
      remove.mutate();
    }
  };

  const submit = (e: FormEvent) => {
    e.preventDefault();
    setError("");
    setProblems([]);
    setConflict(false);
    save.mutate(false);
  };

  const atMoment = fromLocalInput(at);
  const label =
    when === "draft"
      ? "Save draft"
      : when === "now"
        ? post?.status === "failed"
          ? "Try again now"
          : "Publish now"
        : atMoment
          ? `Schedule for ${whenWords(atMoment)}`
          : "Schedule";

  return (
    <Dialog
      open
      onClose={leave}
      wide
      title={post ? (post.status === "draft" ? "Draft" : "Post") : "New post"}
      aside={post ? <PostAside post={post} notice={notice} /> : undefined}
      footer={
        <>
          {post ? (
            <Button
              variant="danger"
              className="mr-auto"
              onClick={askDelete}
              disabled={remove.isPending}
            >
              Delete…
            </Button>
          ) : null}
          <Button
            disabled={uploading || !account}
            onClick={() => {
              setChecking(true);
              check.mutate();
            }}
          >
            Check
          </Button>
          <Button onClick={leave}>Cancel</Button>
          <Button
            variant="solid"
            type="submit"
            form="post"
            disabled={save.isPending || uploading || !account}
          >
            {save.isPending ? "Saving…" : label}
          </Button>
        </>
      }
    >
      <form
        id="post"
        className="flex flex-col gap-4"
        onSubmit={submit}
        onDragEnter={(e) => {
          if (!carriesFiles(e.dataTransfer)) return;
          e.preventDefault();
          depth.current++;
          setDragging(true);
        }}
        onDragOver={(e) => {
          if (carriesFiles(e.dataTransfer)) e.preventDefault();
        }}
        onDragLeave={(e) => {
          if (!carriesFiles(e.dataTransfer)) return;
          depth.current = Math.max(0, depth.current - 1);
          if (depth.current === 0) setDragging(false);
        }}
        onDrop={(e) => {
          if (!carriesFiles(e.dataTransfer)) return;
          e.preventDefault();
          depth.current = 0;
          setDragging(false);
          void add(picturesOf(e.dataTransfer.files));
        }}
        onPaste={(e) => {
          const files = picturesOf(e.clipboardData.files);
          if (!files.length || pastesText(e.target, e.clipboardData, files)) {
            return;
          }
          e.preventDefault();
          void add(files);
        }}
      >
        {post?.status === "failed" && post.error ? (
          <p className="rounded-md bg-fill p-3 text-sm text-accent">
            Not published: {post.error}
          </p>
        ) : null}

        <div className="grid gap-3 sm:grid-cols-2">
          <Field label="Account">
            <Select
              className="w-full"
              value={account}
              onChange={(e) => {
                touch();
                setAccount(Number(e.target.value));
              }}
            >
              {accounts.map((a) => (
                <option key={a.id} value={a.id}>
                  @{a.username}
                  {a.state === "connected" ? "" : " (needs connecting again)"}
                </option>
              ))}
            </Select>
          </Field>
          {platform ? (
            <Group label="Kind">
              <Segmented
                label="Kind"
                value={kind}
                onChange={(k) => {
                  touch();
                  setKind(k);
                }}
                options={platform.kinds.map((k) => ({
                  value: k.id,
                  label: k.name,
                  disabled: !k.available,
                  title: k.available
                    ? undefined
                    : "Not published from here yet",
                }))}
              />
            </Group>
          ) : null}
        </div>

        <Pictures
          pics={pics}
          limits={limits}
          onAdd={(files) => void add(files)}
          dragging={dragging}
          onAlt={(key, alt) => {
            touch();
            setPics((list) =>
              list.map((p) => (p.key === key ? { ...p, alt } : p)),
            );
          }}
          onMove={move}
          onPeople={(key, people) => {
            touch();
            setPics((list) =>
              list.map((p) => (p.key === key ? { ...p, people } : p)),
            );
          }}
          onRemove={(key) => {
            touch();
            setPics((list) => list.filter((p) => p.key !== key));
          }}
        />

        <Field label="Caption">
          <textarea
            rows={6}
            className={`${fieldLook} w-full py-2`}
            placeholder="Caption"
            value={caption}
            onChange={(e) => {
              touch();
              setCaption(e.target.value);
            }}
          />
        </Field>
        {limits ? <CaptionCounts caption={caption} limits={limits} /> : null}

        <div className="grid gap-3 sm:grid-cols-2">
          <Field label="Collaborators" hint={collaboratorsHint}>
            <TextField
              className="w-full"
              value={collaborators}
              onChange={(e) => {
                touch();
                setCollaborators(e.target.value);
              }}
            />
          </Field>
          <Field label="Location" hint={locationHint}>
            <TextField
              className="w-full"
              value={location}
              onChange={(e) => {
                touch();
                setLocation(e.target.value);
              }}
            />
          </Field>
        </div>
        <label className="-mt-1 flex items-center gap-2 text-sm">
          <input
            type="checkbox"
            className="size-4 accent-brand"
            checked={ai}
            onChange={(e) => {
              touch();
              setAI(e.target.checked);
            }}
          />
          Made with AI
          <span className="text-xs text-muted">
            · labelled &ldquo;AI info&rdquo; on Instagram
          </span>
        </label>

        <Group label="When">
          <div className="flex flex-wrap items-center gap-2">
            <Segmented<When>
              label="When"
              value={when}
              onChange={(w) => {
                touch();
                setWhen(w);
              }}
              options={[
                { value: "draft", label: "Draft" },
                { value: "now", label: "Now" },
                { value: "later", label: "Later" },
              ]}
            />
            {when === "later" ? (
              <TextField
                type="datetime-local"
                aria-label="Publish at"
                value={at}
                onChange={(e) => {
                  touch();
                  setAt(e.target.value);
                }}
              />
            ) : null}
          </div>
        </Group>
        <p className="-mt-2 text-xs text-muted">
          {when === "draft"
            ? "Kept here, and published only once it is queued."
            : when === "now"
              ? "Published as soon as it is saved."
              : atMoment && atMoment < Date.now() / 1000
                ? "That time has passed: it is published as soon as it is saved."
                : "Published at that time, in this browser's time zone."}
        </p>

        <Field label="Tags" hint={tagsHint}>
          <TextField
            className="w-full"
            value={tags}
            onChange={(e) => {
              touch();
              setTags(e.target.value);
            }}
          />
        </Field>

        {checking ? (
          <CheckDialog
            title="Check post"
            pending={check.isPending}
            result={check.data}
            error={check.error}
            onAgain={() => check.mutate()}
            onClose={() => setChecking(false)}
          />
        ) : null}

        <div ref={outcome} className="flex flex-col gap-4 empty:hidden">
          {conflict ? (
            <div
              role="alert"
              className="flex flex-wrap items-center gap-3 rounded-md bg-fill p-3 text-sm"
            >
              <span className="text-accent">
                Not saved: the post was changed elsewhere since you opened it.
              </span>
              <Button
                variant="danger"
                disabled={save.isPending}
                onClick={() => save.mutate(true)}
              >
                Overwrite anyway
              </Button>
            </div>
          ) : null}

          {error ? (
            <div className="text-sm text-accent">
              {problems.length > 1 ? (
                <ul className="list-disc pl-5">
                  {problems.map((p) => (
                    <li key={p}>{p}</li>
                  ))}
                </ul>
              ) : (
                <p>{error}</p>
              )}
            </div>
          ) : null}
        </div>
      </form>
    </Dialog>
  );
}

const collaboratorsHint = (
  <>
    <p>
      Up to three Instagram usernames, separated by commas. Each is invited to
      share the post on their own profile, and does once they accept.
    </p>
  </>
);

const locationHint = (
  <>
    <p>
      Instagram takes a place as its Facebook Page. Paste the Page&apos;s
      address, or its ID, from the Page&apos;s About, under Page transparency.
    </p>
    <p>
      An address with only the Page&apos;s name in it is not enough: Check says
      whether Instagram takes it.
    </p>
  </>
);

const tagsHint = (
  <>
    <p>Separated by commas.</p>
    <p>
      Posts that belong together share a tag, as one to Instagram and its twin
      elsewhere. Pressing a tag in the list shows every post that has it.
    </p>
    <p>Kept here, and not published. A published post&apos;s can be changed.</p>
  </>
);

/** Beside a post's title: its id, to name it to somebody or an agent by, and its status. */
function PostAside({ post, notice }: { post: Post; notice?: ReactNode }) {
  return (
    <>
      <span className="inline-flex items-center gap-1 self-center font-mono text-xs text-muted">
        {post.id}
        <CopyButton text={post.id} label="the post's id" />
      </span>
      <StatusBadge post={post} />
      {notice ? (
        <span role="status" className="text-xs text-warn">
          {notice}
        </span>
      ) : null}
    </>
  );
}

function StatusBadge({ post }: { post: Post }) {
  const words: Record<Post["status"], string> = {
    draft: "draft",
    queued: `queued for ${whenWords(post.publishAt)}`,
    publishing: "publishing now",
    published: `published ${whenWords(post.published)}`,
    failed: "failed",
  };
  return (
    <span
      className={`text-xs ${post.status === "failed" ? "text-accent" : "text-muted"}`}
    >
      {words[post.status]}
    </span>
  );
}

/**
 * The pictures, in the order they are published: the first is a post's, or a carousel's cover,
 * whose shape Instagram crops the rest to.
 */
function Pictures({
  pics,
  limits,
  dragging,
  onAdd,
  onAlt,
  onPeople,
  onMove,
  onRemove,
}: {
  pics: Pic[];
  limits: Limits | undefined;
  /** Whether pictures are being dragged over the editor, to be dropped. */
  dragging: boolean;
  onAdd: (files: File[]) => void;
  onAlt: (key: string, alt: string) => void;
  /** Sets the people tagged on a picture. */
  onPeople: (key: string, people: UserTag[]) => void;
  /** Moves a picture from one place to another, counted without it. */
  onMove: (from: number, to: number) => void;
  onRemove: (key: string) => void;
}) {
  const picker = useRef<HTMLInputElement>(null);
  const max = limits?.mediaMax ?? 20;
  // The picture people are being tagged on.
  const [tagging, setTagging] = useState<string | null>(null);
  const tagged = pics.find((p) => p.key === tagging && p.media);
  // The shape every picture is cut to: the cover's, within what the platform takes.
  const cover = pics[0]?.media;
  const cut =
    limits && cover ? shape(limits, cover.width, cover.height) : Number.NaN;

  // The picture held by its handle, which follows the pointer up and down the list.
  const [held, setHeld] = useState<string | null>(null);
  const rows = useRef(new Map<string, HTMLDivElement>());
  const handles = useRef(new Map<string, HTMLButtonElement>());
  // What the window's listeners read, rather than what they closed over when the drag began.
  const latest = useRef({ pics, onMove });
  latest.current = { pics, onMove };
  useEffect(() => {
    if (!held) return;
    // On the window rather than captured by the handle: the row is moved in the page as the drag
    // goes, and a moved element loses its capture.
    const follow = (e: PointerEvent) => {
      const now = latest.current;
      const from = now.pics.findIndex((p) => p.key === held);
      if (from < 0) return;
      // Its place is after every other row whose middle the pointer is below.
      let to = 0;
      for (const p of now.pics) {
        if (p.key === held) continue;
        const r = rows.current.get(p.key)?.getBoundingClientRect();
        if (r && e.clientY > r.top + r.height / 2) to++;
      }
      if (to !== from) now.onMove(from, to);
    };
    const drop = () => setHeld(null);
    window.addEventListener("pointermove", follow);
    window.addEventListener("pointerup", drop);
    window.addEventListener("pointercancel", drop);
    return () => {
      window.removeEventListener("pointermove", follow);
      window.removeEventListener("pointerup", drop);
      window.removeEventListener("pointercancel", drop);
    };
  }, [held]);
  return (
    <Group
      label={`Pictures${pics.length ? ` · ${pics.length} of ${max}` : ""}`}
      hint={
        <>
          <p>
            JPEG, PNG, WebP or GIF. Each is kept as a JPEG at most 1440 pixels
            wide, turned the way the camera held it, without where it was taken.
          </p>
          <p>
            Two or more are a carousel. Every picture is published in the
            cover&apos;s shape, cropped about its middle to within 4:5 upright
            and 1.91:1 across, which is what Instagram takes. What is uploaded
            is kept as it is.
          </p>
          <p>A description is read out to people who cannot see the picture.</p>
        </>
      }
    >
      <div
        className={`flex flex-col gap-2 rounded-md ${dragging ? "ring-2 ring-brand ring-offset-4 ring-offset-bg" : ""} ${held ? "select-none" : ""}`}
      >
        {pics.map((p, i) => {
          const [cw, ch] = p.media
            ? cropTo(p.media.width, p.media.height, cut)
            : [0, 0];
          const cropped =
            p.media && (cw !== p.media.width || ch !== p.media.height);
          return (
            <div
              key={p.key}
              ref={(el) => {
                if (el) rows.current.set(p.key, el);
                else rows.current.delete(p.key);
              }}
              className={`flex items-start gap-2 rounded-md border bg-bg p-2 ${held === p.key ? "border-brand shadow-lg" : "border-line"}`}
            >
              <button
                type="button"
                ref={(el) => {
                  if (el) handles.current.set(p.key, el);
                  else handles.current.delete(p.key);
                }}
                aria-label={`Move picture ${i + 1}`}
                title="Drag to move, or use the arrow keys"
                disabled={pics.length < 2}
                onPointerDown={(e) => {
                  if (e.button !== 0) return;
                  e.preventDefault();
                  setHeld(p.key);
                }}
                onKeyDown={(e) => {
                  const to =
                    e.key === "ArrowUp"
                      ? i - 1
                      : e.key === "ArrowDown"
                        ? i + 1
                        : -1;
                  if (to < 0 || to >= pics.length) return;
                  e.preventDefault();
                  onMove(i, to);
                  // Moved in the page, the handle loses focus; it is given back.
                  requestAnimationFrame(() =>
                    handles.current.get(p.key)?.focus(),
                  );
                }}
                className="cursor-grab touch-none self-stretch rounded-md px-0.5 text-faint hover:bg-fill hover:text-fg active:cursor-grabbing disabled:cursor-default disabled:opacity-30 disabled:hover:bg-transparent"
              >
                <GripIcon />
              </button>
              {/* In the shape it is published in, which is every picture's in the post, filled
                  about the middle as the server cuts it: what goes out, and nothing else. One
                  shape for all, so the fields beside line up without a slot to fill. */}
              <span
                className="relative h-16 shrink-0 overflow-hidden rounded bg-fill sm:h-20"
                style={{
                  aspectRatio: p.media ? `${cw} / ${ch}` : String(cut || 1),
                }}
              >
                <img
                  src={p.media?.url ?? p.preview}
                  alt={p.alt}
                  draggable={false}
                  className={`size-full object-cover ${p.media ? "" : "opacity-50"}`}
                />
                {i === 0 && pics.length > 1 ? (
                  <span className="absolute top-1 left-1 rounded bg-black/60 px-1 text-[10px] text-white">
                    cover
                  </span>
                ) : null}
              </span>
              <div className="flex min-w-0 flex-1 flex-col gap-1.5">
                {/* As tall as what is written in it, where the browser can say: a description is
                    a sentence or two, and a field one line high showed its start. */}
                <textarea
                  rows={2}
                  className={`${fieldLook} w-full resize-none py-1.5 [field-sizing:content]`}
                  aria-label={`Description of picture ${i + 1}`}
                  placeholder="Description"
                  value={p.alt}
                  maxLength={limits?.altText}
                  onChange={(e) => onAlt(p.key, e.target.value)}
                />
                <p className="text-xs text-muted">
                  {p.error ? (
                    <span className="text-accent">
                      {p.name}: {p.error}
                    </span>
                  ) : p.media ? (
                    <>
                      {p.media.width} × {p.media.height},{" "}
                      {ratio(p.media.width, p.media.height)}
                      {cropped
                        ? ` · cropped to ${ratio(cw, ch)} when published`
                        : ""}
                      {" · "}
                      <button
                        type="button"
                        className="underline-offset-2 hover:text-fg hover:underline"
                        onClick={() => setTagging(p.key)}
                      >
                        {p.people.length
                          ? `${p.people.length} tagged`
                          : "Tag people"}
                      </button>
                    </>
                  ) : (
                    `Uploading ${p.name ?? ""}…`
                  )}
                </p>
              </div>
              <IconButton label="Take out" onClick={() => onRemove(p.key)}>
                <CrossIcon />
              </IconButton>
            </div>
          );
        })}
        {tagged?.media ? (
          <PeopleDialog
            media={tagged.media}
            alt={tagged.alt}
            people={tagged.people}
            cut={cut}
            max={limits?.userTags ?? 20}
            onDone={(people) => {
              onPeople(tagged.key, people);
              setTagging(null);
            }}
            onClose={() => setTagging(null)}
          />
        ) : null}
        <div>
          <input
            ref={picker}
            type="file"
            accept="image/jpeg,image/png,image/webp,image/gif"
            multiple
            hidden
            aria-label="Pictures to add"
            onChange={(e) => {
              onAdd(picturesOf(e.target.files));
              e.target.value = "";
            }}
          />
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <Button
              disabled={pics.length >= max}
              onClick={() => picker.current?.click()}
            >
              {pics.length ? "Add more pictures…" : "Add pictures…"}
            </Button>
            <span className="text-xs text-muted">or drop or paste them</span>
          </div>
        </div>
      </div>
    </Group>
  );
}

/**
 * People tagged on a picture, placed where they are in it as it is published: pressed on, a point
 * gets a number and a username to fill in. What is kept is the point in the picture as uploaded,
 * which stays put whatever shape the post is cut to later.
 */
function PeopleDialog({
  media: m,
  alt,
  people: was,
  cut,
  max,
  onDone,
  onClose,
}: {
  media: Media;
  alt: string;
  people: UserTag[];
  /** The shape the picture is published in, NaN for its own. */
  cut: number;
  max: number;
  onDone: (people: UserTag[]) => void;
  onClose: () => void;
}) {
  const [people, setPeople] = useState(was);
  const [fresh, setFresh] = useState(-1);
  const to = Number.isNaN(cut) ? m.width / m.height : cut;
  const [cw, ch] = cropTo(m.width, m.height, to);
  const place = (e: MouseEvent<HTMLButtonElement>) => {
    const r = e.currentTarget.getBoundingClientRect();
    const [x, y] = fromCut(
      (e.clientX - r.left) / r.width,
      (e.clientY - r.top) / r.height,
      m.width,
      m.height,
      to,
    );
    setFresh(people.length);
    setPeople([...people, { username: "", x, y }]);
  };
  return (
    <Dialog
      open
      onClose={onClose}
      title="Tag people"
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button
            variant="solid"
            onClick={() =>
              onDone(
                people.flatMap((t) => {
                  const username = t.username.trim().replace(/^@/, "");
                  return username ? [{ ...t, username }] : [];
                }),
              )
            }
          >
            Done
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3 text-sm">
        <p className="text-muted">
          {people.length >= max
            ? `Instagram takes ${max} on a picture.`
            : "Press where somebody is."}
        </p>
        <button
          type="button"
          aria-label="Tag somebody here"
          disabled={people.length >= max}
          onClick={place}
          className="relative mx-auto block w-full max-w-sm cursor-crosshair overflow-hidden rounded bg-fill disabled:cursor-default"
          style={{ aspectRatio: `${cw} / ${ch}` }}
        >
          <img
            src={m.url}
            alt={alt}
            draggable={false}
            className="size-full object-cover"
          />
          {people.map((t, i) => {
            const [u, v] = toCut(t.x, t.y, m.width, m.height, to);
            return (
              <span
                key={i}
                className="absolute flex size-5 -translate-x-1/2 -translate-y-1/2 items-center justify-center rounded-full bg-black/70 text-[10px] text-white ring-2 ring-white"
                style={{ left: `${u * 100}%`, top: `${v * 100}%` }}
              >
                {i + 1}
              </span>
            );
          })}
        </button>
        {people.length ? (
          <ul className="flex flex-col gap-2">
            {people.map((t, i) => (
              <li key={i} className="flex items-center gap-2">
                <span className="w-5 text-center text-xs text-muted tabular-nums">
                  {i + 1}
                </span>
                <TextField
                  className="w-full"
                  aria-label={`Username of person ${i + 1}`}
                  placeholder="Instagram account"
                  // An Instagram account to tag, not a sign-in: kept from password managers.
                  autoComplete="off"
                  data-1p-ignore=""
                  data-lpignore="true"
                  data-bwignore="true"
                  autoFocus={i === fresh}
                  value={t.username}
                  onChange={(e) =>
                    setPeople(
                      people.map((p, j) =>
                        j === i ? { ...p, username: e.target.value } : p,
                      ),
                    )
                  }
                  // In the post's form, where Enter would save the post.
                  onKeyDown={(e) => {
                    if (e.key === "Enter") e.preventDefault();
                  }}
                />
                <IconButton
                  label={`Untag person ${i + 1}`}
                  onClick={() => setPeople(people.filter((_, j) => j !== i))}
                >
                  <CrossIcon />
                </IconButton>
              </li>
            ))}
          </ul>
        ) : null}
      </div>
    </Dialog>
  );
}

/** Whether a drag carries files, rather than text or a link from the page. */
function carriesFiles(data: DataTransfer | null): boolean {
  return !!data && Array.from(data.types).includes("Files");
}

/** The pictures among files: whatever is not one is left out rather than uploaded to be refused. */
function picturesOf(files: FileList | null): File[] {
  return Array.from(files ?? []).filter((f) => f.type.startsWith("image/"));
}

/**
 * Whether a paste into a field is the text it carries rather than its pictures: there is text,
 * and it is more than the files' names, which is all a file copied in Finder carries beside it.
 */
function pastesText(
  target: EventTarget,
  data: DataTransfer,
  files: File[],
): boolean {
  if (!(
    target instanceof HTMLTextAreaElement || target instanceof HTMLInputElement
  )) {
    return false;
  }
  const text = data.getData("text/plain").trim();
  return text !== "" && !files.some((f) => f.name === text);
}

function IconButton({
  label,
  disabled,
  onClick,
  children,
}: {
  label: string;
  disabled?: boolean;
  onClick: () => void;
  children: ReactNode;
}) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      disabled={disabled}
      onClick={onClick}
      className="rounded-md p-1.5 text-faint hover:bg-fill hover:text-fg disabled:opacity-30 disabled:hover:bg-transparent"
    >
      {children}
    </button>
  );
}

/** One count against its limit, red once it is over. */
function part(n: number, max: number, what: string) {
  return (
    <span className={n > max ? "text-accent" : undefined}>
      {n} / {max} {what}
    </span>
  );
}

/** How much of the caption's room is used, each count turning red once it is over. */
function CaptionCounts({
  caption,
  limits,
}: {
  caption: string;
  limits: Limits;
}) {
  const c = counts(caption);
  return (
    <p className="-mt-2 flex flex-wrap gap-x-3 text-xs text-muted tabular-nums">
      {part(c.characters, limits.caption, "characters")}
      {part(c.hashtags, limits.hashtags, "hashtags")}
      {part(c.mentions, limits.mentions, "mentions")}
    </p>
  );
}

/** A post that is out, or going: looked at, and not changed from here. */
function PostView({
  post,
  limits,
  tab,
  onClose,
}: {
  post: Post;
  limits: Limits | undefined;
  tab: Tab;
  onClose: () => void;
}) {
  const [tagging, setTagging] = useState(false);
  const cover = post.media[0];
  // The shape it went out in: the cover's, within what the platform took.
  const cut =
    limits && cover ? shape(limits, cover.width, cover.height) : undefined;
  const client = useQueryClient();
  const confirm = useConfirm();
  const remove = useMutation({
    mutationFn: () => deletePostsById(post.id),
    onSuccess: () => {
      client.invalidateQueries({ queryKey: qk.posts });
      onClose();
    },
  });
  return (
    <Dialog
      open
      onClose={onClose}
      wide
      title="Post"
      aside={<PostAside post={post} />}
      footer={
        <>
          {post.status === "published" ? (
            <Button
              variant="danger"
              className="mr-auto"
              disabled={remove.isPending}
              onClick={async () => {
                if (
                  await confirm({
                    title: "Delete it from publicio?",
                    message:
                      "It stays on Instagram; only publicio forgets it. Delete it on Instagram itself to take it down.",
                    confirm: "Delete from publicio",
                    danger: true,
                  })
                ) {
                  remove.mutate();
                }
              }}
            >
              Delete from publicio…
            </Button>
          ) : null}
          <Button variant="solid" onClick={onClose}>
            Close
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3 text-sm">
        <p className="text-muted">
          @{post.account.username}
          {post.author ? `, by ${post.author.username}` : ""}
          {post.permalink ? (
            <>
              {" · "}
              <a
                href={post.permalink}
                target="_blank"
                rel="noreferrer"
                className="inline-flex items-center gap-1 underline underline-offset-2 hover:text-fg"
              >
                See it on Instagram <ExternalIcon />
              </a>
            </>
          ) : null}
        </p>
        <div className="grid grid-cols-3 gap-2 sm:grid-cols-4">
          {post.media.map((m) => (
            <img
              key={m.id}
              src={m.url}
              alt={m.alt}
              title={m.alt}
              style={cut ? { aspectRatio: String(cut) } : undefined}
              className="w-full rounded object-cover"
            />
          ))}
        </div>
        <p className="whitespace-pre-wrap break-words">
          {post.caption || <span className="text-faint">No caption</span>}
        </p>
        <PostExtras post={post} />
        <div className="flex flex-wrap items-center gap-1.5">
          {post.tags.map((t) => (
            <TagLink key={t} tag={t} href={paths.posts(tab, null, t)} />
          ))}
          <Button onClick={() => setTagging(true)}>
            {post.tags.length ? "Change tags…" : "Add tags…"}
          </Button>
        </div>
        {tagging ? (
          <TagsDialog post={post} onClose={() => setTagging(false)} />
        ) : null}
        {remove.error ? (
          <p className="text-accent">{messageOf(remove.error)}</p>
        ) : null}
      </div>
    </Dialog>
  );
}

/** What a post carried beside its pictures and caption, when it carried anything. */
function PostExtras({ post }: { post: Post }) {
  const people = post.media.reduce((n, m) => n + m.people.length, 0);
  const parts = [
    post.collaborators.length
      ? `with ${post.collaborators.map((c) => `@${c}`).join(", ")}`
      : "",
    people ? `${people} tagged` : "",
    post.location ? `location ${post.location}` : "",
    post.aiGenerated ? "made with AI" : "",
  ].filter(Boolean);
  return parts.length ? (
    <p className="text-muted">{parts.join(" · ")}</p>
  ) : null;
}

/** A post's tags and nothing else, which a post that is out takes as well as one that is not. */
function TagsDialog({ post, onClose }: { post: Post; onClose: () => void }) {
  const client = useQueryClient();
  const [text, setText] = useState(tagsText(post.tags));
  const save = useMutation({
    mutationFn: () => putPostsByIdTags(post.id, tagsOf(text)),
    onSuccess: (saved) => {
      client.setQueryData(qk.post(post.id), saved);
      client.invalidateQueries({ queryKey: qk.posts });
      onClose();
    },
  });
  return (
    <Dialog
      open
      onClose={onClose}
      title="Tags"
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button
            variant="solid"
            type="submit"
            form="tags"
            disabled={save.isPending}
          >
            {save.isPending ? "Saving…" : "Save"}
          </Button>
        </>
      }
    >
      <form
        id="tags"
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        <Field label="Tags" hint={tagsHint}>
          <TextField
            className="w-full"
            autoFocus
            value={text}
            onChange={(e) => setText(e.target.value)}
          />
        </Field>
        {save.error ? (
          <p className="text-sm text-accent">{messageOf(save.error)}</p>
        ) : null}
      </form>
    </Dialog>
  );
}
