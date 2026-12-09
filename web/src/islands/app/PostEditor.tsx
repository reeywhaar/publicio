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
import { DateTimeField } from "@app/components/DateTimeField";
import { useConfirm } from "@app/components/Confirm";
import { CopyButton } from "@app/components/CopyButton";
import { Dialog } from "@app/components/Dialog";
import { DummyLines } from "@app/components/Dummy";
import { Field, Group } from "@app/components/Field";
import { GripIcon, CrossIcon, ExternalIcon } from "@app/components/icons/Icon";
import { Segmented } from "@app/components/Segmented";
import { Thumb } from "@app/components/Thumb";
import { Select } from "@app/components/Select";
import { fieldLook, TextField } from "@app/components/TextField";
import {
  fromLocalInput,
  playTime,
  toLocalInput,
  when as whenWords,
} from "@app/format";
import {
  newKind,
  paths,
  type Open,
  type Tab,
  type Tag,
} from "@app/islands/app/route";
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
  const id = open !== null && !newKind(open) ? open : null;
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
              : "Couldn't load the post."}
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
      key={opened ? `${opened.id}-${opened.version}` : open}
      post={opened}
      kind={opened?.kind ?? newKind(open) ?? "post"}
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
  /** Whether it is a video, known from the file before it is uploaded. */
  video: boolean;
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
  kind,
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
  /** What kind of post it is: chosen when it is made, and its for good. */
  kind: string;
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
        video: m.kind === "video",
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
        pic: {
          key: nextKey(),
          video: f.type.startsWith("video/"),
          alt: "",
          people: [],
          preview,
          name: f.name,
        },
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

  // What the kind takes, and so what is shown. Only what is shown is saved: a story made by an
  // agent with a caption loses it here, as the editor shows no caption to clear.
  const takes = {
    caption: !limits || limits.caption > 0,
    alt: !limits || limits.altText > 0,
    people: !limits || limits.userTags > 0,
    collaborators: !limits || limits.collaborators > 0,
    location: !limits || limits.location,
    ai: !limits || limits.aiLabel,
  };
  const input = (): PostInput => ({
    account,
    kind,
    caption: takes.caption ? caption : "",
    status: when === "draft" ? "draft" : "queued",
    publishAt: when === "later" ? (fromLocalInput(at) ?? 0) : 0,
    media: pics.flatMap((p) =>
      p.media
        ? [
            {
              id: p.media.id,
              alt: takes.alt && !p.video ? p.alt.trim() : "",
              people: takes.people && !p.video ? p.people : [],
            },
          ]
        : [],
    ),
    tags: tagsOf(tags),
    collaborators: takes.collaborators ? usernamesOf(collaborators) : [],
    location: takes.location ? location.trim() : "",
    aiGenerated: takes.ai && ai,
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
        title: "Reload and discard your changes?",
        message: "Your unsaved changes will be lost.",
        confirm: "Reload",
        danger: true,
      }))
    ) {
      onReload();
    }
  };
  // What the header says of the post having been changed elsewhere since it was opened.
  const notice = gone ? (
    "Deleted."
  ) : post && latest && latest.version !== post.version ? (
    <>
      {latest.status === "published"
        ? "Published."
        : latest.status === "publishing"
          ? "Publishing now."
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
        message: "Your unsaved changes will be lost.",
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
            ? "It will be removed from the schedule and won't be published."
            : "This can't be undone.",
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

  const named = kindNames[kind] ?? "Post";
  const atMoment = fromLocalInput(at);
  // One word for a time: the time is in the field above, and a label carrying it changed width,
  // and moved the buttons beside it, as the day did.
  const label =
    when === "draft"
      ? "Save draft"
      : when === "now"
        ? post?.status === "failed"
          ? "Try again now"
          : "Publish now"
        : "Schedule";

  return (
    <Dialog
      open
      onClose={leave}
      wide
      title={post ? named : `New ${named.toLowerCase()}`}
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
          void add(mediaOf(e.dataTransfer.files, limits));
        }}
        onPaste={(e) => {
          const files = mediaOf(e.clipboardData.files, limits);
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

        {takes.caption ? (
          <>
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
            {limits ? (
              <CaptionCounts caption={caption} limits={limits} />
            ) : null}
          </>
        ) : null}

        {takes.collaborators || takes.location ? (
          <div className="grid gap-3 sm:grid-cols-2">
            {takes.collaborators ? (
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
            ) : null}
            {takes.location ? (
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
            ) : null}
          </div>
        ) : null}
        {takes.ai ? (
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
              · shows an &ldquo;AI info&rdquo; label on Instagram
            </span>
          </label>
        ) : null}

        <Group label="When">
          <div className="flex flex-wrap items-start gap-2">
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
              <DateTimeField
                label="Publish at"
                value={at}
                onChange={(v) => {
                  touch();
                  setAt(v);
                }}
              />
            ) : null}
          </div>
        </Group>
        <p className="-mt-2 text-xs text-muted">
          {when === "draft"
            ? "Not published until you schedule it."
            : when === "now"
              ? "Publishes right after you save."
              : atMoment && atMoment < Date.now() / 1000
                ? "That time has passed. It will publish right after you save."
                : "In your time zone."}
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
                Not saved: someone else changed this post after you opened it.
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
      Up to 3 Instagram usernames, separated by commas. Each gets an invite to
      show the post on their profile too.
    </p>
  </>
);

const locationHint = (
  <>
    <p>
      The place&apos;s Facebook Page ID, or a Page link that contains it. The ID
      is in the Page&apos;s About section, under Page transparency.
    </p>
    <p>Use Check to see if Instagram accepts it.</p>
  </>
);

const tagsHint = (
  <>
    <p>Separated by commas.</p>
    <p>
      Give related posts the same tag, like the Instagram and X versions of one
      post. Click a tag in the list to see all its posts.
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
 * whose shape Instagram crops the rest to. A story's picture or video, or a reel's video, is one.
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
  const images = limits?.images ?? true;
  const videos = limits?.videos ?? false;
  const takesAlt = !limits || limits.altText > 0;
  const takesPeople = !limits || limits.userTags > 0;
  // What it is called, by what the kind takes: pictures for a post, one of either for a story, a
  // video for a reel.
  const one =
    images && videos ? "picture or video" : videos ? "video" : "picture";
  // The picture people are being tagged on.
  const [tagging, setTagging] = useState<string | null>(null);
  const tagged = pics.find((p) => p.key === tagging && p.media);
  // The shape every picture is cut to: the cover's, within what the platform takes.
  const cover = pics[0]?.media;
  const cut =
    limits && cover ? shape(limits, cover.width, cover.height) : Number.NaN;

  // The picture held by its handle. It stays where it is, faded, while a line shows the gap it
  // would be dropped into, and moves there when it is let go: nothing moves under the pointer.
  const [held, setHeld] = useState<string | null>(null);
  // The gap it would go into: before the row at that place, or after the last at the length.
  const [gap, setGap] = useState<number | null>(null);
  const rows = useRef(new Map<string, HTMLDivElement>());
  const handles = useRef(new Map<string, HTMLButtonElement>());
  // What the window's listeners read, rather than what they closed over when the drag began.
  const latest = useRef({ pics, onMove, gap });
  latest.current = { pics, onMove, gap };
  useEffect(() => {
    if (!held) return;
    const from = () => latest.current.pics.findIndex((p) => p.key === held);
    // The gap is after every row whose middle the pointer is below. One either side of the held
    // row is where it is already, and no gap at all.
    const follow = (e: PointerEvent) => {
      const at = from();
      if (at < 0) return;
      let g = 0;
      for (const p of latest.current.pics) {
        const r = rows.current.get(p.key)?.getBoundingClientRect();
        if (r && e.clientY > r.top + r.height / 2) g++;
      }
      setGap(g === at || g === at + 1 ? null : g);
    };
    const drop = () => {
      const at = from();
      const g = latest.current.gap;
      if (at >= 0 && g !== null) latest.current.onMove(at, g > at ? g - 1 : g);
      setHeld(null);
      setGap(null);
    };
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
      label={
        max > 1
          ? `Pictures${pics.length ? ` · ${pics.length} of ${max}` : ""}`
          : one[0]!.toUpperCase() + one.slice(1)
      }
      hint={
        max > 1 ? (
          <>
            <p>
              JPEG, PNG, WebP or GIF. Saved as JPEG, up to 1440 px wide, with
              location data removed.
            </p>
            <p>
              Two or more pictures make a carousel. All pictures are cropped
              from the center to the first one&apos;s shape, between 4:5 and
              1.91:1, as Instagram requires. Your uploads aren&apos;t changed.
            </p>
            <p>
              Descriptions are read aloud to people who can&apos;t see the
              picture.
            </p>
          </>
        ) : (
          <>
            {images ? (
              <p>
                A picture: JPEG, PNG, WebP or GIF, saved as JPEG up to 1440 px
                wide. It&apos;s published uncut.
              </p>
            ) : null}
            {limits && videos ? (
              <p>
                {images ? "A video" : "MP4 or MOV"}
                {images ? ": MP4 or MOV" : ""},{" "}
                {lengths(limits.durationMin, limits.durationMax)}, up to{" "}
                {Math.round(limits.videoBytesMax / 2 ** 20)} MB.
              </p>
            ) : null}
            {videos ? (
              <p>
                Videos are published as uploaded, without re-encoding. Export
                them as H.264 with AAC sound, 1080 × 1920.
              </p>
            ) : null}
          </>
        )
      }
    >
      <div
        className={`flex flex-col gap-2 rounded-md ${dragging ? "ring-2 ring-brand ring-offset-4 ring-offset-bg" : ""} ${held ? "select-none" : ""}`}
      >
        {pics.map((p, i) => {
          // A video goes out as it is; only pictures are cut.
          const [cw, ch] = !p.media
            ? [0, 0]
            : p.video
              ? [p.media.width, p.media.height]
              : cropTo(p.media.width, p.media.height, cut);
          const cropped =
            p.media && (cw !== p.media.width || ch !== p.media.height);
          return (
            <div
              key={p.key}
              ref={(el) => {
                if (el) rows.current.set(p.key, el);
                else rows.current.delete(p.key);
              }}
              className={`relative flex items-start gap-2 rounded-md border border-line bg-bg p-2 ${held === p.key ? "opacity-40" : ""}`}
            >
              {/* The gap it would be dropped into: a line in the space between rows, drawn over
                  it rather than in the flow, so no row moves while the pointer does. */}
              {gap === i ? (
                <span className="pointer-events-none absolute inset-x-0 -top-[5px] h-0.5 rounded bg-brand" />
              ) : null}
              {gap === pics.length && i === pics.length - 1 ? (
                <span className="pointer-events-none absolute inset-x-0 -bottom-[5px] h-0.5 rounded bg-brand" />
              ) : null}
              {max > 1 ? (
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
              ) : null}
              {/* In the shape it is published in, which is every picture's in the post, filled
                  about the middle as the server cuts it: what goes out, and nothing else. One
                  shape for all, so the fields beside line up without a slot to fill. */}
              <span
                className="relative h-16 shrink-0 overflow-hidden rounded bg-fill sm:h-20"
                style={{
                  aspectRatio: p.media
                    ? `${cw} / ${ch}`
                    : p.video
                      ? "9 / 16"
                      : String(cut || 1),
                }}
              >
                <Thumb
                  url={p.media?.url ?? p.preview ?? ""}
                  video={p.video}
                  alt={p.alt}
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
                {takesAlt && !p.video ? (
                  <textarea
                    rows={2}
                    className={`${fieldLook} w-full resize-none py-1.5 [field-sizing:content]`}
                    aria-label={`Description of picture ${i + 1}`}
                    placeholder="Description"
                    value={p.alt}
                    maxLength={limits?.altText}
                    onChange={(e) => onAlt(p.key, e.target.value)}
                  />
                ) : null}
                <p className="text-xs text-muted">
                  {p.error ? (
                    <span className="text-accent">
                      {p.name}: {p.error}
                    </span>
                  ) : p.media ? (
                    <>
                      {p.media.width} × {p.media.height},{" "}
                      {ratio(p.media.width, p.media.height)}
                      {p.video ? ` · ${playTime(p.media.durationMs)}` : ""}
                      {cropped
                        ? ` · cropped to ${ratio(cw, ch)} when published`
                        : ""}
                      {takesPeople && !p.video ? (
                        <>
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
                      ) : null}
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
        {/* One a kind holds one of is taken out to be replaced: a button to add a second, never
            to be enabled, is not offered beside it. */}
        <div hidden={max === 1 && pics.length > 0}>
          <input
            ref={picker}
            type="file"
            accept={[
              ...(images ? ["image/jpeg,image/png,image/webp,image/gif"] : []),
              ...(videos ? videoTypes : []),
            ].join(",")}
            multiple={max > 1}
            hidden
            aria-label={max > 1 ? "Pictures to add" : `A ${one} to add`}
            onChange={(e) => {
              onAdd(mediaOf(e.target.files, limits));
              e.target.value = "";
            }}
          />
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <Button
              disabled={pics.length >= max}
              onClick={() => picker.current?.click()}
            >
              {max > 1
                ? pics.length
                  ? "Add more pictures"
                  : "Add pictures"
                : `Add a ${one}`}
            </Button>
            <span className="text-xs text-muted">
              or drop or paste {max > 1 ? "them" : "it"}
            </span>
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
            ? `Instagram allows up to ${max} tags per picture.`
            : "Click on a person to tag them."}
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

/** The videos the server keeps: MP4 and MOV. */
const videoTypes = ["video/mp4", "video/quicktime"];

/**
 * What a kind takes among files: pictures, videos or either. The rest is left out rather than
 * uploaded to be refused.
 */
function mediaOf(files: FileList | null, limits: Limits | undefined): File[] {
  return Array.from(files ?? []).filter((f) =>
    videoTypes.includes(f.type)
      ? (limits?.videos ?? false)
      : f.type.startsWith("image/") && (limits?.images ?? true),
  );
}

const kindNames: Record<string, string> = {
  post: "Post",
  story: "Story",
  reel: "Reel",
};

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

/** Seconds as said: whole minutes from two on, "15 minutes"; "60 seconds" below. */
const said = (s: number) =>
  s >= 120 && s % 60 === 0 ? `${s / 60} minutes` : `${s} seconds`;

/** A video's shortest and longest, as said: "3 to 60 seconds", "3 seconds to 15 minutes". */
function lengths(min: number, max: number): string {
  const [a, b] = [said(min), said(max)];
  return a.endsWith(" seconds") && b.endsWith(" seconds")
    ? `${min} to ${b}`
    : `${a} to ${b}`;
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
                    title: "Delete from publicio?",
                    message:
                      "The post stays on Instagram. To remove it there, delete it in Instagram.",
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
          {post.media.map((m) =>
            m.kind === "video" ? (
              <video
                key={m.id}
                src={m.url}
                controls
                playsInline
                preload="metadata"
                className="w-full rounded bg-fill"
              />
            ) : (
              <img
                key={m.id}
                src={m.url}
                alt={m.alt}
                title={m.alt}
                style={cut ? { aspectRatio: String(cut) } : undefined}
                className="w-full rounded object-cover"
              />
            ),
          )}
        </div>
        {/* A story has nothing written to show, and no lack of it to say. */}
        {limits && !limits.caption ? null : (
          <p className="whitespace-pre-wrap break-words">
            {post.caption || <span className="text-faint">No caption</span>}
          </p>
        )}
        <PostExtras post={post} />
        <div className="flex flex-wrap items-center gap-1.5">
          {post.tags.map((t) => (
            <TagLink key={t} tag={t} href={paths.posts(tab, null, t)} />
          ))}
          <Button onClick={() => setTagging(true)}>
            {post.tags.length ? "Change tags" : "Add tags"}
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
