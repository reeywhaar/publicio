# Conventions

The same as appstoreanalytics' and f2b's, so they read as one codebase. Settled once here so it
is not re-argued in review.

## Words

One name per thing, in identifiers, the API, the docs and the interface.

| word | means | in code |
| --- | --- | --- |
| user | somebody who signs in, with a username and a password of their own | `User`, `users` |
| email | an address a user proved they read, by a code mailed to it; mail to them goes there | `Email`, `StartEmail`, `ConfirmEmail` |
| platform | where posts go: Instagram now, others later | `Platform`, `PlatformInstagram` |
| account | one account on a platform, connected to post to | `Account`, `accounts` |
| connect | letting publicio post to an account, through the platform's own sign-in | `Connect`, `connectStart` |
| post | what is published: pictures and a caption, to one account; named by an id of eight characters of Crockford's base32, `8qw4tz9k`, as taskio names a task | `Post`, `posts`, `ids` |
| kind | what sort of post, as a platform has them: a post, a story, a reel | `Kind`, `kind` |
| picture | an image uploaded for a post, kept as a JPEG | `Media`, `media` |
| caption | a post's text | `Caption` |
| draft | a post kept, and not published until it is queued | `StatusDraft` |
| queue | the posts waiting for their time, soonest first | `StatusQueued`, `ClaimDue` |
| container | what Instagram makes a post from before publishing it | `ContainerID` |
| token | an API token, what a script or an agent sends instead of a password; never an account's | `Token`, `tokens` |
| access token | what a platform gave for an account, kept for it alone | `AccessToken` |
| agent access | a link that shows an agent a temporary token, with a brief on using it | `accessBrief`, `AccessLinkFor` |
| scope | what a token may do: read, or read and write | `ScopeRead`, `ScopeWrite` |
| link | what lets somebody set a password, once, for a day: an invitation, which makes a user, or a reset | `Link`, `LinkInvitation`, `LinkReset` |
| session | a browser signed in, and where it was last used from | `Session`, `sessions` |
| relay | the mail server letters are handed to | `Relay`, `smtp` |

**"Media" in code, "picture" in words.** Instagram's API names what is published media, and the
code follows it; the interface and the docs say picture, which is what somebody uploads.

## American spelling

`color`, `favorite`, `canceled`.

## Comments

**Why, never what.** A comment restating the line under it is noise. A comment recording the
reason a line is written the way it is stops somebody "simplifying" it back into a bug.

**No prose.** A sentence or two. An argument that needs more belongs in `docs/`, and the comment
points at it.

**No history.** Never "this used to be X". Git holds that.

**No negations.** A comment explains the code that is there, not what is absent and why. A
decision not to do something belongs in `docs/`, where somebody asking the question finds it.

**Say it once.** The same reason in a function, its test and its caller is three copies to keep
true.

**Package doc comments are expected**, and are the right place for the argument a package
exists to make.

## Docs

`docs/` holds the decisions, one file per subject. A heading states the decision and the text
under it gives the reason:

```md
## An attempt cut short is finished from its container, not published twice
```

Not `## Retries`. A reader scanning the headings learns what was decided without opening a
section. A decision is written down in the change that makes it.

## Commits

**One or two lines.** A declarative sentence saying what the change accomplishes. Capitalized,
no trailing period, no prefix, no conventional-commit tag, no ticket number.

```
A post queued for now wakes the queue rather than waiting for its next look
```

**No trailers. No `Co-Authored-By`. No generated-with footer.** Ever, whoever or whatever wrote
the change.

## Go

- `gofmt` clean; CI fails on anything it would rewrite.
- Tests beside sources as `*_test.go`, named as sentences:
  `TestARevokedTokenFailsThePostAndAsksForTheAccountToBeConnectedAgain`.
- Errors wrap with `%w` and name what was being done. What a person is shown is written for
  them, in `store.Invalid`/`NotFound`/`Conflict`, mapped onto a status in one place, `api.fail`.
- `context.Context` first on anything that can block, and every wait bounded. Everything that
  talks to Instagram or a relay can.
- Injectable clocks (`Store.SetClock`), so a test drives time rather than sleeping through it.
- `/api/v1` is JSON:API 1.1 and the interface's `/api` is plain JSON, over the same handlers'
  logic: a change to what a post is goes to both, and to `openapi.json`.
- `internal/store` is the only package that writes SQL. `internal/instagram` is the only one that
  speaks to Instagram, and knows nothing of the database. `internal/media` is the only one that
  writes pictures.
- A platform's stand-in, `internal/instagram/standin`, is what tests publish to; nothing in a
  test reaches the network.

## Interface

**Every add or change happens in a dialog that holds it until Save.** Save sends the whole change
at once; a refusal leaves everything as it was typed, with the server's sentence. Leaving the
post editor with changes in it asks first.

A delete or a sign-out elsewhere asks first, in the application's own dialog. A button whose
label ends in "…" asks for confirmation before it acts: Remove…, Revoke…, Delete…. One that opens
a dialog to do something (New token, Edit, Set up) or acts at once has no "…". "…" after a word
that is not a button says something is in progress: Saving…, Checking….

## TypeScript

- Prettier, default settings; oxlint.
- Components are `PascalCase.tsx`; everything else is `camelCase.ts`.
- Imports use the `@app/*` alias, never `../../`.
- `strict`, `noUncheckedIndexedAccess`, `noUnusedLocals`, `noUnusedParameters`,
  `verbatimModuleSyntax`.
- Server state is TanStack Query's; where the app is, is the address bar's, the post open in the
  editor included. Nothing else holds state that outlives a component.
- Colors are semantic tokens in `web/src/main.css`. A component names what a color is for
  (`brand`, `warn`, `good`), never a hex.
- One function per route in `web/src/api/actions.ts`, named mechanically from it:
  `PUT /api/posts/{id}` is `putPostsById`. The interface speaks its own plain API, never
  `/api/v1`, which is for scripts and agents.

## Time

- `main.go` pins `time.Local = time.UTC`. Every moment stored and logged is UTC.
- **A moment is Unix seconds in an `INTEGER` column, `0` for none**, and Unix seconds in the API.
- The interface shows and takes moments in the browser's own zone: a post scheduled for 18:00 is
  18:00 where whoever scheduled it is. A letter, which has no zone to go by, says UTC.

## Migrations

Named `<timestamp>_<snake_case_name>.go`, the timestamp being the UTC moment the file was
written, `date -u +%Y%m%d%H%M%S`, which is their order. **Never edit a released migration**:
every database past it has recorded it as applied.

## Logging

`log/slog`, JSON, one line a record. Log what an operator needs: a post published or not and
why, a token tried or refused, a refused password and from where, an account connected.

**Never** a password, a cookie, an API token, an account's access token, a link's token, or a
request's query, but for one: the invitation logged at startup when nobody can sign in, which is
the only way into a new instance. A user is named by id, a post by id; a caption stays out.
