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

## Instagram fetches the pictures from publicio

The API takes a picture's address, never its bytes: Instagram fetches it while it makes the post.
So every picture is served at `/media/<id>.jpg` to anybody, without signing in. The id is 32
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

## What Instagram would refuse is refused on queuing

Instagram takes a caption of up to 2,200 characters, with up to 30 hashtags and 20 mentions, and
up to 20 pictures in a carousel. A post queued
that breaks any of these is refused there and then, `422 not_publishable`, with each reason,
rather than failing at its time with nobody watching. A draft is kept whatever it holds, and says
what stands in the way.

The rules are `internal/instagram/rules.go`, and the interface counts the caption the same way as
it is typed. Instagram has the last word, and a post it refuses anyway fails with its words.

## A post is a single picture or a carousel; stories and reels are named, not published

A post with one picture is a single-image post; with two or more, a carousel, captioned as a
whole, each picture with its own description. The first is the cover, and the order is changed in
the editor by dragging a picture by its handle.

## A picture of any shape is cropped about its middle, not refused

Instagram takes pictures from 4:5 upright to 1.91:1 across, and crops a carousel to its cover's
shape. A picture's shape is not something somebody posting should have to fix: every picture of a
post is published in the cover's shape, brought within that range, cut about its middle. A tall
phone screenshot goes out as 4:5; a carousel whose cover is square goes out square throughout. The
cut is made when the post is published and kept beside the picture, which stays as it was
uploaded, so changing the cover changes the cut. The editor says how each picture will be cut.

Stories and reels are listed as kinds, so the API and the interface already have a place for
them, and are refused until they are done: a reel is a video, which needs uploading through
Instagram's resumable upload rather than an address, and a story has no caption.

## A token is tried every week, and its user mailed when it stops working

A token lasts as its configuration says: for ever, unless that says otherwise. It stops working
when the app is taken out of the accounts' business portfolio (**Business settings → Integrations
→ Connected apps**), or an account is moved to another portfolio. publicio tries every token a
week old by reading its account, every hour it looks, which keeps the account's username, name
and picture as they are on Instagram too.

An account needs connecting again when Meta stops taking its token, or when its token is within a
week of running out. Whoever connected it is mailed, at most every three days while nothing
changes, and the account says so under Accounts. Its queued posts fail at their time until it is
connected again.

## The API version is pinned

Every request names `v27.0`, in `internal/app`. Meta keeps a version for about two years, and a
newer one may change what a field means; moving to one is a change of its own, made after
reading Meta's changelog.

## Publishing is limited by Instagram

An account can publish 50 posts through the API in a moving 24 hours, a carousel counting as one.
A post over the limit fails with Instagram's words; publicio does not count ahead of it.
