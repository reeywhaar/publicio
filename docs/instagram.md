# Instagram

How publicio reaches Instagram, what to set up in Meta's dashboard for it, and why it is done
this way.

## Setting up

publicio connects accounts through an app of your own in Meta's developer dashboard, with Meta's
Unified Login. It takes a few minutes, and the app can stay in development mode while only you
and your team use it.

1. **A business portfolio to own the app**, made at <https://business.facebook.com> if you have
   none. Meta's docs ask that it be separate from the portfolio the Instagram accounts are in:
   that one is chosen when an account is connected, and can be made then, signing in with
   Facebook.
2. At <https://developers.facebook.com/apps>, **Create app**, with the use case **Manage messaging
   & content on Instagram**, and give it to the portfolio: **API setup with Unified login** asks
   for one until it has it.
3. Under **App settings → Basic**, the **App ID** and **App secret** are
   `PUBLICIO_INSTAGRAM_APP_ID` and `PUBLICIO_INSTAGRAM_APP_SECRET`: the Meta app's own.
4. Under **Instagram → API setup with Unified login**, make a login configuration:
   - its token a business integration system user's, which does not run out: the default. One
     set to run out is mailed about a week ahead, and its accounts connected again then;
   - its permissions `instagram_basic` and `instagram_content_publish`, and nothing more;
   - its redirect address, exactly:

     ```
     https://publicio.example.com/oauth/instagram/callback
     ```

     Your `PUBLICIO_PUBLIC_URL`, then `/oauth/instagram/callback`. Meta refuses a sign-in that
     comes back anywhere else.

   Its ID is `PUBLICIO_INSTAGRAM_CONFIG_ID`.
5. While the app is in development mode, each Instagram account to connect is added there as an
   **Instagram tester**, and accepts the invitation in Instagram (**Settings → Website
   permissions → Apps and websites → Tester invites**). Whoever signs in needs a role on the app,
   and full control of the accounts' business portfolio. An app that goes live, through Meta's
   App Review, needs no testers, and is only worth it for accounts that are not yours.
6. Each account must be a **professional account**, business or creator, which any Instagram
   account can switch to in its settings. A personal account cannot be published to through the
   API.

Then **Accounts → Connect Instagram** in publicio. Meta asks to sign in, with Instagram or
Facebook, afresh every time rather than going on as whoever the browser is signed in as; then
which business portfolio, which accounts, one or several, and to confirm the permissions. Every
account shared is connected. Pressing it again connects others.

**Check**, beside an account, tries everything publishing takes but publishing: that its token
reaches it, that it may publish, and that Instagram fetches a test picture from
`PUBLICIO_PUBLIC_URL` and makes a post of it. That post is never published, and Instagram forgets
it in a day, so an account can be tried without a post appearing on it. What is left untried is
the last call, which publishes, with the same token.

`PUBLICIO_PUBLIC_URL` must be `https://` and reachable from the internet: Instagram fetches
every picture from it when a post is published. See below.

## The Instagram API with Unified Login

Meta has three ways in. With Facebook Login, an Instagram account is reached through the Facebook
Page it is linked to. With Instagram Login, the professional account signs in itself, on
Instagram, and needs no Page; it is what publicio used first, and an app made now cannot have it:
Meta's migration guide says newly created apps can't set it up. Unified Login is what is left, and
what Meta recommends: the account signs in with Instagram or with Facebook, needs no Page, and
one sign-in can share several accounts.

What a connection may do, and for how long, is the login configuration's to say rather than a
scope publicio asks for. The token is a business integration system user's, scoped to the
accounts' business portfolio rather than to whoever signed in, and reaches every account the
sign-in shared: publicio keeps it with each. The Graph API is graph.facebook.com.

A Facebook Page, when publicio publishes to Facebook, is a platform of its own, beside this one.

## Through a proxy, where Instagram is blocked

Under **Settings → Proxy**, publicio can send every request to Meta through a
[proxio](https://github.com/reeywhaar/proxio) server somewhere Instagram is reachable: give its
address and a token made there with `proxio token create publicio`, and **Check** before saving.
It is one setting for the whole instance.

Each request goes to proxio's `/proxy` with a nonced token, made fresh each time and useless five
minutes later, so no log on the way keeps a working credential, and with `hide=1`, so Meta is not
told this server's address. Only publicio's own requests go through it: the browser still signs in
at facebook.com directly, and Instagram still fetches pictures from `PUBLICIO_PUBLIC_URL`.

## Instagram fetches the pictures and videos from publicio

The API takes a picture's address, never its bytes: Instagram fetches it while it makes the post.
So every picture is served at `/media/<id>.jpg` to anybody, without signing in, and every video at
`/media/<id>.mp4` or `.mov`, in ranges for whoever asks for part of it. The id is 32
random bytes, which nobody guesses, and is never listed anywhere a stranger can read; a picture
is as private as its address, and once its post is published it is public on Instagram anyway.
Pictures no post has are deleted a day after they were uploaded.

This is also why the public address has to be one Instagram can reach: a publicio on a home
network behind no proxy can connect accounts, and then every post fails with Instagram's "media
download has failed".

## Every picture is kept as a JPEG at most 1440 pixels wide

Instagram publishes JPEG only, and scales anything wider than 1440 down. A picture is taken as
JPEG, PNG, WebP or GIF, turned the way the camera's EXIF says it was held, drawn onto white where
it is transparent, scaled to at most 1440 wide, and written as a JPEG at quality 90. Nothing else
in the file survives, which drops where a photo was taken along with the camera that took it.

The original is not kept: what is published is what publicio holds, and one copy is what a
backup carries.

## A video is kept as it came

publicio has no encoder. A video is taken as MP4 or MOV, up to 300 MB, and kept byte for byte;
only its size, length and how it is turned are read from it, to say before it is due what
Instagram would refuse. So export it the way Instagram takes it: H.264 or HEVC with AAC sound, at
most 1920 pixels wide, 30 frames a second or so; 1080×1920 for a story or a reel. A video in
another codec uploads and is refused by Instagram when it is published, or by Check.

## What Instagram would refuse is refused on queuing

Instagram takes a caption of up to 2,200 characters, with up to 30 hashtags and 20 mentions, and
up to 20 pictures in a carousel. A story's video is 3 to 60 seconds and up to 100 MB; a reel's,
3 seconds to 15 minutes and up to 300 MB. A post queued
that breaks any of these is refused there and then, `422 not_publishable`, with each reason,
rather than failing at its time with nobody watching. A draft is kept whatever it holds, and says
what stands in the way.

The rules are `internal/instagram/rules.go`, and the interface counts the caption the same way as
it is typed. Instagram has the last word, and a post it refuses anyway fails with its words.

## A post, a story or a reel

A post's kind is chosen when it is made, from **New**, and doesn't change: what it holds is made
for its kind, and a write that changes the kind is refused. To make a story of a post, make a new
story.

A post with one picture is a single-image post; with two or more, a carousel, captioned as a
whole, each picture with its own description. The first is the cover, and the order is changed in
the editor by dragging a picture by its handle. A post has pictures only: a video goes out as a
reel.

A story is one picture or one video. It has nothing written: no caption, collaborators, location
or AI label, which Instagram's API does not take on one. People can be tagged on a story's
picture. Its picture goes out as it is, uncut, from 1:10 to 10:1; Instagram fits it to the screen.

A reel is one video, with a caption, collaborators, a location and the AI label, and is shown in
the feed as well as under Reels. Its cover is the frame Instagram picks. Pictures in a reel and
the description of a video are not things Instagram's API takes.

## People, collaborators, a location and the AI label

What Instagram's own app adds to a post beside its pictures and caption, publicio sends with it:

- **People tagged** on a picture, each at a point of it. The point is kept in the picture as it
  was uploaded and moved into the crop when it is published, so reordering the pictures, which
  changes the crop, leaves everybody where they were; one in what the crop cuts away goes to its
  edge. Instagram takes 20 on a picture, and only public accounts.
- **Collaborators**, up to three usernames, each invited to share the post on their own profile.
- **A location**, which Instagram takes as a Facebook Page's id: the Page of the place. Searching
  for places is a Meta feature that takes App Review, so the field takes the id, from the Page's
  About under Page transparency, or the Page's address when it has the id in it.
- **Made with AI**, which Instagram shows as "AI info".

On a carousel, the people are each item's, and the rest the carousel's: Instagram takes them
nowhere else. Product tags are not sent: they take an Instagram Shop and two more permissions.
Paid partnership labels and polls are Facebook Login's only, and Unified Login does not have them.

Nothing about these can be read back from Instagram once published, so what publicio shows is
what it sent.

## Check: a post made and not published

**Check**, in the editor, has Instagram make the post as the editor has it, saved or not:
every picture cut to shape, with its description and the people on it, and the post with its
caption, location, collaborators and label. It waits for Instagram to say it took them, up to a
minute, and leaves them unpublished, to be forgotten in a day. A location id that is no place's,
or a username that is no account's, is refused there rather than when the post is due. Each check
counts towards the 400 containers an account may make a day. A video takes Instagram longer, and
its check waits up to three minutes.

## A picture of any shape is cropped about its middle, not refused

Instagram takes pictures from 4:5 upright to 1.91:1 across, and crops a carousel to its cover's
shape. A picture's shape is not something somebody posting should have to fix: every picture of a
post is published in the cover's shape, brought within that range, cut about its middle. A tall
phone screenshot goes out as 4:5; a carousel whose cover is square goes out square throughout. The
cut is made when the post is published and kept beside the picture, which stays as it was
uploaded, so changing the cover changes the cut. The editor says how each picture will be cut.

## A token is tried every week, and its user mailed when it stops working

A token lasts as its configuration says: for ever, unless that says otherwise. It stops working
when the app is taken out of the accounts' business portfolio (**Business settings → Integrations
→ Connected apps**), or an account is moved to another portfolio. publicio tries every token a
week old by reading its account, every hour it looks, which keeps the account's username, name
and picture as they are on Instagram too.

Instagram gives a picture's address signed to stop working within days, so the picture itself is
kept: fetched when the account is connected or checked, through the proxy when there is one, and
served at `/pictures/<key>` to anybody, as post media are. The key is random and changes when the
picture does. An account whose picture is not kept yet is checked within the hour.

An account needs connecting again when Meta stops taking its token, or when its token is within a
week of running out. Its user is mailed, at most every three days while nothing
changes, and the account says so under Accounts. Its queued posts fail at their time until it is
connected again.

## The API version is pinned

Every request names `v27.0`, in `internal/app`. Meta keeps a version for about two years, and a
newer one may change what a field means; moving to one is a change of its own, made after
reading Meta's changelog.

## Publishing is limited by Instagram

An account can publish 50 posts through the API in a moving 24 hours, a carousel counting as one.
A post over the limit fails with Instagram's words; publicio does not count ahead of it.
