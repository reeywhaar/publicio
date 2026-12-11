package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"publicio/internal/ids"
)

// Post statuses. A draft is kept and nothing more; a queued post is published at publish_at;
// publishing is one being sent now; published and failed are how that went.
const (
	StatusDraft      = "draft"
	StatusQueued     = "queued"
	StatusPublishing = "publishing"
	StatusPublished  = "published"
	StatusFailed     = "failed"
)

// Statuses are every status, in the order a post goes through them.
var Statuses = []string{StatusDraft, StatusQueued, StatusPublishing, StatusPublished, StatusFailed}

// editable are the statuses a post can be changed in: not while it is being sent, and not once
// it is out, since a platform's post is not changed from here.
var editable = []string{StatusDraft, StatusQueued, StatusFailed}

// captionMax bounds what is kept, whatever a platform takes, which its own rules say.
const captionMax = 10000

// mediaMax bounds how many pictures a post holds, whatever a platform takes.
const mediaMax = 50

// altMax bounds a picture's description.
const altMax = 1000

// A post has at most tagsMax tags, each at most tagMax characters.
const (
	tagsMax = 20
	tagMax  = 50
)

// Whatever a platform takes, a picture has at most peopleMax people tagged on it, a post at most
// collaboratorsMax collaborators, a platform's username is at most handleMax characters, and a
// location at most locationMax.
const (
	peopleMax        = 50
	collaboratorsMax = 10
	handleMax        = 100
	locationMax      = 200
)

// Kinds of media.
const (
	MediaImage = "image"
	MediaVideo = "video"
)

// Media is a picture or a video uploaded for a post.
type Media struct {
	ID     string
	UserID int64
	// Kind is image or video; Mime what its file is: image/jpeg, video/mp4 or video/quicktime.
	Kind string
	Mime string
	// Width and Height are as it is shown: a video turned as its file says it was held.
	Width  int
	Height int
	Bytes  int64
	// DurationMs is a video's length, 0 for a picture.
	DurationMs int64
	CreatedAt  time.Time
}

// IsVideo is whether it is a video.
func (m Media) IsVideo() bool { return m.Kind == MediaVideo }

// File is its file's name in the media directory, and in its address.
func (m Media) File() string {
	switch m.Mime {
	case "video/mp4":
		return m.ID + ".mp4"
	case "video/quicktime":
		return m.ID + ".mov"
	}
	return m.ID + ".jpg"
}

// PostMedia is a picture as a post has it: in its place, with its description and the people
// tagged on it.
type PostMedia struct {
	Media
	AltText string
	People  []UserTag
}

// UserTag is somebody tagged on a picture: their username, at a point from 0 to 1 across and down
// the picture as it was uploaded. A platform that crops it is told the point in what is left.
type UserTag struct {
	Username string  `json:"username"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
}

// Post is one post, with its pictures in order.
type Post struct {
	// ID is eight characters of Crockford's base32, for a person or an agent to type.
	ID        string
	AccountID int64
	Kind      string
	Caption   string
	Status    string
	// PublishAt is when a queued post goes out, and when a published or failed one was meant to.
	PublishAt time.Time
	// RetryAt holds a queued post back after an attempt that may work later.
	RetryAt  time.Time
	Attempts int
	// AuthorID is 0 when its author is gone.
	AuthorID    int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
	PublishedAt time.Time
	ContainerID string
	ExternalID  string
	Permalink   string
	// Error is why the last attempt did not go through.
	Error string
	Media []PostMedia
	// Tags tie a post to others, in the order written: the same tag on a post and its twin.
	Tags []string
	// Collaborators are the usernames invited to share the post on their own profiles.
	Collaborators []string
	// Location is the platform's id for the place the post is from, "" for none.
	Location string
	// AIGenerated is whether the post says it was made with AI.
	AIGenerated bool
	// Version goes up with every change to the post, from 1.
	Version int
}

// MediaRef is a picture as a post is written with it.
type MediaRef struct {
	ID      string
	AltText string
	People  []UserTag
}

// PostInput is a post as it is written: everything that is not the outcome of publishing it.
type PostInput struct {
	AccountID int64
	Kind      string
	Caption   string
	// Status is draft or queued.
	Status string
	// PublishAt is when a queued post goes out; zero is now.
	PublishAt     time.Time
	Media         []MediaRef
	Tags          []string
	Collaborators []string
	Location      string
	AIGenerated   bool
	// Version is the post's as it was read before this was written, for UpdatePost to refuse the
	// write if it was changed since; 0 writes whatever it is.
	Version int
}

// AddMedia keeps a picture or a video whose file is written already.
func (s *Store) AddMedia(ctx context.Context, m Media) (Media, error) {
	m.CreatedAt = s.Now()
	if m.Kind == "" {
		m.Kind, m.Mime = MediaImage, "image/jpeg"
	}
	_, err := s.writer.ExecContext(ctx,
		`INSERT INTO media (id, user_id, kind, mime, width, height, bytes, duration_ms, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, nullID(m.UserID), m.Kind, m.Mime, m.Width, m.Height, m.Bytes, m.DurationMs, unix(m.CreatedAt))
	if err != nil {
		return Media{}, fmt.Errorf("keep a picture: %w", err)
	}
	return m, nil
}

const mediaColumns = `id, coalesce(user_id, 0), kind, mime, width, height, bytes, duration_ms, created_at`

func scanMedia(row interface{ Scan(...any) error }) (Media, error) {
	var (
		m       Media
		created int64
	)
	err := row.Scan(&m.ID, &m.UserID, &m.Kind, &m.Mime, &m.Width, &m.Height, &m.Bytes, &m.DurationMs, &created)
	m.CreatedAt = fromUnix(created)
	return m, err
}

// GetMedia is one picture, or ErrNotFound.
func (s *Store) GetMedia(ctx context.Context, id string) (Media, error) {
	m, err := scanMedia(s.reader.QueryRowContext(ctx, `SELECT `+mediaColumns+` FROM media WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Media{}, NotFound("There is no picture %s; upload it first.", id)
	}
	return m, err
}

// UnusedMedia is the pictures no post has, uploaded before a moment: what was uploaded and then
// left out, or whose post was deleted.
func (s *Store) UnusedMedia(ctx context.Context, before time.Time) ([]string, error) {
	rows, err := s.reader.QueryContext(ctx,
		`SELECT id FROM media WHERE created_at < ?
		   AND NOT EXISTS (SELECT 1 FROM post_media WHERE media_id = media.id)`, unix(before))
	if err != nil {
		return nil, fmt.Errorf("unused pictures: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// DeleteMedia forgets a picture no post has.
func (s *Store) DeleteMedia(ctx context.Context, id string) error {
	_, err := s.writer.ExecContext(ctx,
		`DELETE FROM media WHERE id = ? AND NOT EXISTS (SELECT 1 FROM post_media WHERE media_id = ?)`, id, id)
	return err
}

const postColumns = `id, account_id, kind, caption, status, publish_at, retry_at, attempts,
	coalesce(author_id, 0), created_at, updated_at, published_at, container_id, external_id, permalink, error,
	collaborators, location, ai_generated, version`

func scanPost(row interface{ Scan(...any) error }) (Post, error) {
	var (
		p                                           Post
		publish, retry, created, updated, published int64
		collaborators                               string
	)
	err := row.Scan(&p.ID, &p.AccountID, &p.Kind, &p.Caption, &p.Status, &publish, &retry, &p.Attempts,
		&p.AuthorID, &created, &updated, &published, &p.ContainerID, &p.ExternalID, &p.Permalink, &p.Error,
		&collaborators, &p.Location, &p.AIGenerated, &p.Version)
	p.PublishAt, p.RetryAt = fromUnix(publish), fromUnix(retry)
	p.CreatedAt, p.UpdatedAt, p.PublishedAt = fromUnix(created), fromUnix(updated), fromUnix(published)
	p.Collaborators = []string{}
	if err == nil {
		err = json.Unmarshal([]byte(collaborators), &p.Collaborators)
	}
	return p, err
}

// jsonOf is a list as a column keeps it.
func jsonOf(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

// PostOf is one of a user's posts, one to an account of theirs, or ErrNotFound for one that is
// not, or is somebody else's.
func (s *Store) PostOf(ctx context.Context, userID int64, id string) (Post, error) {
	if err := s.owns(ctx, s.reader, userID, id); err != nil {
		return Post{}, err
	}
	return s.Post(ctx, id)
}

type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// owns refuses a post that is not one of a user's as not there at all: what is somebody else's is
// not said to exist.
func (s *Store) owns(ctx context.Context, q querier, userID int64, id string) error {
	var owner int64
	err := q.QueryRowContext(ctx,
		`SELECT a.user_id FROM posts p JOIN accounts a ON a.id = p.account_id WHERE p.id = ?`, id).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && owner != userID) {
		return NotFound("There is no post %s.", id)
	}
	return err
}

// Post is one post with its pictures, whoever's, or ErrNotFound: for the queue, and for what has
// checked whose it is already.
func (s *Store) Post(ctx context.Context, id string) (Post, error) {
	p, err := scanPost(s.reader.QueryRowContext(ctx, `SELECT `+postColumns+` FROM posts WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Post{}, NotFound("There is no post %s.", id)
	}
	if err != nil {
		return Post{}, fmt.Errorf("post: %w", err)
	}
	list := []Post{p}
	if err := s.complete(ctx, list); err != nil {
		return Post{}, err
	}
	return list[0], nil
}

// PostQuery is which posts to list.
type PostQuery struct {
	// Statuses are the statuses to list, every one when empty.
	Statuses  []string
	AccountID int64
	// UserID is whose posts, those to their accounts; everybody's when 0, which only the queue asks.
	UserID int64
	// Tag is a tag the posts have, as somebody wrote it; any when empty.
	Tag    string
	Limit  int
	Offset int
}

// where is the condition for the posts a query names, other than by status, and its arguments.
func (q PostQuery) where() ([]string, []any) {
	var (
		where []string
		args  []any
	)
	if q.UserID != 0 {
		where = append(where, "account_id IN (SELECT id FROM accounts WHERE user_id = ?)")
		args = append(args, q.UserID)
	}
	if q.AccountID != 0 {
		where = append(where, "account_id = ?")
		args = append(args, q.AccountID)
	}
	if tag := tidyTag(q.Tag); tag != "" {
		where = append(where, "EXISTS (SELECT 1 FROM post_tags WHERE post_id = posts.id AND tag = ?)")
		args = append(args, tag)
	}
	return where, args
}

func joined(where []string) string {
	if len(where) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(where, " AND ")
}

// Posts lists posts, and says how many there are in all. Queued ones come soonest first;
// everything else the latest first, by when it went out or was last changed.
func (s *Store) Posts(ctx context.Context, q PostQuery) ([]Post, int, error) {
	where, args := q.where()
	if len(q.Statuses) > 0 {
		marks := strings.Repeat("?, ", len(q.Statuses))
		where = append(where, "status IN ("+marks[:len(marks)-2]+")")
		for _, st := range q.Statuses {
			args = append(args, st)
		}
	}
	cond := joined(where)
	var total int
	if err := s.reader.QueryRowContext(ctx, `SELECT count(*) FROM posts`+cond, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count posts: %w", err)
	}
	order := ` ORDER BY CASE status WHEN 'queued' THEN 0 WHEN 'publishing' THEN 0 ELSE 1 END,
		CASE WHEN status IN ('queued', 'publishing') THEN max(publish_at, retry_at) END ASC,
		CASE WHEN status = 'published' THEN published_at ELSE updated_at END DESC, rowid DESC`
	rows, err := s.reader.QueryContext(ctx,
		`SELECT `+postColumns+` FROM posts`+cond+order+` LIMIT ? OFFSET ?`,
		append(args, q.Limit, q.Offset)...)
	if err != nil {
		return nil, 0, fmt.Errorf("posts: %w", err)
	}
	defer rows.Close()
	out := []Post{}
	for rows.Next() {
		p, err := scanPost(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("posts: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	rows.Close()
	return out, total, s.complete(ctx, out)
}

// PostTotals is how many of the posts a query names there are in each status, whatever
// statuses it names.
func (s *Store) PostTotals(ctx context.Context, q PostQuery) (map[string]int, error) {
	where, args := q.where()
	rows, err := s.reader.QueryContext(ctx, `SELECT status, count(*) FROM posts`+joined(where)+` GROUP BY status`, args...)
	if err != nil {
		return nil, fmt.Errorf("count posts: %w", err)
	}
	defer rows.Close()
	out := map[string]int{}
	for _, st := range Statuses {
		out[st] = 0
	}
	for rows.Next() {
		var (
			st string
			n  int
		)
		if err := rows.Scan(&st, &n); err != nil {
			return nil, err
		}
		out[st] = n
	}
	return out, rows.Err()
}

// complete fills in each post's pictures and tags.
func (s *Store) complete(ctx context.Context, posts []Post) error {
	if err := s.withMedia(ctx, posts); err != nil {
		return err
	}
	return s.withTags(ctx, posts)
}

// withTags fills in each post's tags, in the order they were written.
func (s *Store) withTags(ctx context.Context, posts []Post) error {
	if len(posts) == 0 {
		return nil
	}
	at := map[string]int{}
	ids := make([]any, len(posts))
	for i, p := range posts {
		at[p.ID] = i
		ids[i] = p.ID
		posts[i].Tags = []string{}
	}
	marks := strings.Repeat("?, ", len(ids))
	rows, err := s.reader.QueryContext(ctx,
		`SELECT post_id, tag FROM post_tags WHERE post_id IN (`+marks[:len(marks)-2]+`) ORDER BY post_id, position`, ids...)
	if err != nil {
		return fmt.Errorf("a post's tags: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var postID, tag string
		if err := rows.Scan(&postID, &tag); err != nil {
			return fmt.Errorf("a post's tags: %w", err)
		}
		i := at[postID]
		posts[i].Tags = append(posts[i].Tags, tag)
	}
	return rows.Err()
}

// tidyTag is a tag as it is kept: lowercase, its spaces one wherever there were several, none
// around it.
func tidyTag(tag string) string {
	return strings.ToLower(strings.Join(strings.Fields(tag), " "))
}

// Tags are tags as they are kept, each tidied and once, the empty left out; or why they cannot be.
func Tags(list []string) ([]string, error) {
	out := []string{}
	for _, t := range list {
		t = tidyTag(t)
		switch {
		case t == "" || slices.Contains(out, t):
			continue
		case strings.Contains(t, ","):
			return nil, Invalid("A tag has no comma in it: commas are what separate tags where they are typed.")
		case len([]rune(t)) > tagMax:
			return nil, Invalid("A tag is at most %d characters.", tagMax)
		}
		out = append(out, t)
	}
	if len(out) > tagsMax {
		return nil, Invalid("A post has at most %d tags.", tagsMax)
	}
	return out, nil
}

func writeTags(ctx context.Context, tx *sql.Tx, postID string, tags []string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM post_tags WHERE post_id = ?`, postID); err != nil {
		return err
	}
	for i, t := range tags {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO post_tags (post_id, tag, position) VALUES (?, ?, ?)`, postID, t, i); err != nil {
			return err
		}
	}
	return nil
}

// withMedia fills in each post's pictures.
func (s *Store) withMedia(ctx context.Context, posts []Post) error {
	if len(posts) == 0 {
		return nil
	}
	at := map[string]int{}
	ids := make([]any, len(posts))
	for i, p := range posts {
		at[p.ID] = i
		ids[i] = p.ID
		posts[i].Media = []PostMedia{}
	}
	marks := strings.Repeat("?, ", len(ids))
	rows, err := s.reader.QueryContext(ctx,
		`SELECT pm.post_id, pm.alt_text, pm.people, m.id, coalesce(m.user_id, 0), m.kind, m.mime, m.width, m.height,
		        m.bytes, m.duration_ms, m.created_at
		   FROM post_media pm JOIN media m ON m.id = pm.media_id
		  WHERE pm.post_id IN (`+marks[:len(marks)-2]+`) ORDER BY pm.post_id, pm.position`, ids...)
	if err != nil {
		return fmt.Errorf("a post's pictures: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			postID  string
			pm      PostMedia
			people  string
			created int64
		)
		if err := rows.Scan(&postID, &pm.AltText, &people, &pm.ID, &pm.UserID, &pm.Kind, &pm.Mime, &pm.Width, &pm.Height,
			&pm.Bytes, &pm.DurationMs, &created); err != nil {
			return fmt.Errorf("a post's pictures: %w", err)
		}
		pm.People = []UserTag{}
		if err := json.Unmarshal([]byte(people), &pm.People); err != nil {
			return fmt.Errorf("a picture's people: %w", err)
		}
		pm.CreatedAt = fromUnix(created)
		i := at[postID]
		posts[i].Media = append(posts[i].Media, pm)
	}
	return rows.Err()
}

// Username is a username as it is kept: without the @ it may be typed with, and in lowercase,
// which is how a platform tells one account from another.
func Username(name string) string {
	return strings.ToLower(strings.TrimPrefix(strings.TrimSpace(name), "@"))
}

// Tidy is what a post must be, whatever its platform, that needs nothing looked up to say: it
// comes back as it is kept, or with why it cannot be.
func Tidy(in PostInput) (PostInput, error) {
	in.Caption = strings.ReplaceAll(in.Caption, "\r\n", "\n")
	switch {
	case len([]rune(in.Caption)) > captionMax:
		return in, Invalid("A caption is at most %d characters.", captionMax)
	case len(in.Media) > mediaMax:
		return in, Invalid("A post has at most %d pictures.", mediaMax)
	}
	tags, err := Tags(in.Tags)
	if err != nil {
		return in, err
	}
	in.Tags = tags
	collaborators := []string{}
	for _, c := range in.Collaborators {
		if c = Username(c); c != "" && !slices.Contains(collaborators, c) {
			collaborators = append(collaborators, c)
		}
	}
	if len(collaborators) > collaboratorsMax {
		return in, Invalid("A post has at most %d collaborators.", collaboratorsMax)
	}
	in.Collaborators = collaborators
	if in.Location = strings.TrimSpace(in.Location); len(in.Location) > locationMax {
		return in, Invalid("A location is at most %d characters.", locationMax)
	}
	media := make([]MediaRef, len(in.Media))
	for i, m := range in.Media {
		m.AltText = strings.TrimSpace(m.AltText)
		if len([]rune(m.AltText)) > altMax {
			return in, Invalid("A picture's description is at most %d characters.", altMax)
		}
		people := []UserTag{}
		for _, t := range m.People {
			t.Username = Username(t.Username)
			switch {
			case t.Username == "":
				return in, Invalid("Somebody tagged on picture %d has no username.", i+1)
			case len(t.Username) > handleMax:
				return in, Invalid("A username is at most %d characters.", handleMax)
			case t.X < 0 || t.X > 1 || t.Y < 0 || t.Y > 1:
				return in, Invalid("Somebody tagged on picture %d is off it: x and y are from 0 to 1.", i+1)
			}
			people = append(people, t)
		}
		if len(people) > peopleMax {
			return in, Invalid("A picture has at most %d people tagged on it.", peopleMax)
		}
		m.People = people
		media[i] = m
	}
	in.Media = media
	return in, nil
}

// checkInput is what every post must be, whatever its platform: to one of its user's accounts, a
// draft or a post queued, and with pictures they uploaded.
func (s *Store) checkInput(ctx context.Context, tx *sql.Tx, userID int64, in *PostInput) error {
	if in.Status != StatusDraft && in.Status != StatusQueued {
		return Invalid("A post is written as a draft or queued: status is %q or %q.", StatusDraft, StatusQueued)
	}
	tidy, err := Tidy(*in)
	if err != nil {
		return err
	}
	*in = tidy
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM accounts WHERE id = ? AND user_id = ?`, in.AccountID, userID).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return Invalid("There is no account %d.", in.AccountID)
	}
	seen := map[string]bool{}
	for _, m := range in.Media {
		if seen[m.ID] {
			return Invalid("Picture %s is in the post twice.", m.ID)
		}
		seen[m.ID] = true
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM media WHERE id = ? AND user_id = ?`, m.ID, userID).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			return Invalid("There is no picture %s; upload it first.", m.ID)
		}
	}
	if in.Status == StatusQueued && in.PublishAt.IsZero() {
		in.PublishAt = s.Now()
	}
	return nil
}

func writeMedia(ctx context.Context, tx *sql.Tx, postID string, media []MediaRef) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM post_media WHERE post_id = ?`, postID); err != nil {
		return err
	}
	for i, m := range media {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO post_media (post_id, position, media_id, alt_text, people) VALUES (?, ?, ?, ?, ?)`,
			postID, i, m.ID, m.AltText, jsonOf(m.People)); err != nil {
			return err
		}
	}
	return nil
}

// CreatePost writes a new post, under an id minted for it: again, on the rare clash.
func (s *Store) CreatePost(ctx context.Context, authorID int64, in PostInput) (Post, error) {
	var id string
	now := s.Now()
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if err := s.checkInput(ctx, tx, authorID, &in); err != nil {
			return err
		}
		for range 5 {
			id = ids.New()
			_, err := tx.ExecContext(ctx,
				`INSERT INTO posts (id, account_id, kind, caption, status, publish_at, author_id, created_at, updated_at,
				   collaborators, location, ai_generated)
				 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				id, in.AccountID, in.Kind, in.Caption, in.Status, unix(in.PublishAt), nullID(authorID), unix(now), unix(now),
				jsonOf(in.Collaborators), in.Location, in.AIGenerated)
			if isUnique(err) {
				continue
			}
			if err != nil {
				return err
			}
			if err := writeTags(ctx, tx, id, in.Tags); err != nil {
				return err
			}
			return writeMedia(ctx, tx, id, in.Media)
		}
		return errors.New("no id was free in five tries")
	})
	if err != nil {
		return Post{}, wrap("write a post", err)
	}
	return s.Post(ctx, id)
}

// UpdatePost rewrites a post that is a draft, queued or failed. What an earlier attempt left is
// forgotten: what is published now is what was just written.
func (s *Store) UpdatePost(ctx context.Context, userID int64, id string, in PostInput) (Post, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if err := s.owns(ctx, tx, userID, id); err != nil {
			return err
		}
		if err := editableIn(ctx, tx, id); err != nil {
			return err
		}
		var (
			version int
			kind    string
		)
		if err := tx.QueryRowContext(ctx, `SELECT version, kind FROM posts WHERE id = ?`, id).Scan(&version, &kind); err != nil {
			return err
		}
		if in.Version != 0 && version != in.Version {
			return Changed("Not saved: the post was changed elsewhere since it was opened here.")
		}
		if err := s.checkInput(ctx, tx, userID, &in); err != nil {
			return err
		}
		// A kind is what the rest of a post is made for: a story's picture and a reel's caption.
		// It is chosen once, when the post is made.
		if in.Kind != kind {
			return Invalid("A %s can't be changed to a %s. Make a new one.", kind, in.Kind)
		}
		_, err := tx.ExecContext(ctx,
			`UPDATE posts SET account_id = ?, kind = ?, caption = ?, status = ?, publish_at = ?,
			   collaborators = ?, location = ?, ai_generated = ?,
			   retry_at = 0, attempts = 0, container_id = '', error = '', updated_at = ?, version = version + 1
			 WHERE id = ?`,
			in.AccountID, in.Kind, in.Caption, in.Status, unix(in.PublishAt),
			jsonOf(in.Collaborators), in.Location, in.AIGenerated, unix(s.Now()), id)
		if err != nil {
			return err
		}
		if err := writeTags(ctx, tx, id, in.Tags); err != nil {
			return err
		}
		return writeMedia(ctx, tx, id, in.Media)
	})
	if err != nil {
		return Post{}, wrap("rewrite a post", err)
	}
	return s.Post(ctx, id)
}

// SetTags rewrites a post's tags and nothing else, whatever its status: they are publicio's and
// go to no platform, so a post that is out is tied to one written after it.
func (s *Store) SetTags(ctx context.Context, userID int64, id string, tags []string) (Post, error) {
	tags, err := Tags(tags)
	if err != nil {
		return Post{}, err
	}
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		if err := s.owns(ctx, tx, userID, id); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE posts SET updated_at = ?, version = version + 1 WHERE id = ?`, unix(s.Now()), id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return NotFound("There is no post %s.", id)
		}
		return writeTags(ctx, tx, id, tags)
	})
	if err != nil {
		return Post{}, wrap("tag a post", err)
	}
	return s.Post(ctx, id)
}

// editableIn refuses a post that is being sent or is out already.
func editableIn(ctx context.Context, tx *sql.Tx, id string) error {
	var status string
	err := tx.QueryRowContext(ctx, `SELECT status FROM posts WHERE id = ?`, id).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return NotFound("There is no post %s.", id)
	}
	if err != nil {
		return err
	}
	switch {
	case status == StatusPublishing:
		return Conflict("The post is being published right now, and cannot be changed.")
	case !slices.Contains(editable, status):
		return Conflict("The post is published already, and is not changed from here.")
	}
	return nil
}

// DeletePost forgets one of a user's posts: not one being sent. A published post stays on its
// platform.
func (s *Store) DeletePost(ctx context.Context, userID int64, id string) (Post, error) {
	p, err := s.PostOf(ctx, userID, id)
	if err != nil {
		return Post{}, err
	}
	res, err := s.writer.ExecContext(ctx, `DELETE FROM posts WHERE id = ? AND status <> ?`, id, StatusPublishing)
	if err != nil {
		return Post{}, fmt.Errorf("delete a post: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Post{}, Conflict("The post is being published right now. Delete it once that is done.")
	}
	return p, nil
}

// ClaimDue takes the queued post that is due soonest for publishing, marking it so, or nil when
// none is due. Posts due at one moment go in the order they were written: rowid is the order of
// writing, where an id is random. Nothing else takes a post being published: not the next claim, and not an edit.
func (s *Store) ClaimDue(ctx context.Context) (*Post, error) {
	now := unix(s.Now())
	var id string
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx,
			`SELECT id FROM posts WHERE status = ? AND publish_at <= ? AND retry_at <= ?
			  ORDER BY publish_at, rowid LIMIT 1`, StatusQueued, now, now).Scan(&id)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx,
			`UPDATE posts SET status = ?, attempts = attempts + 1, updated_at = ?, version = version + 1 WHERE id = ?`,
			StatusPublishing, now, id)
		return err
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("claim a post: %w", err)
	}
	p, err := s.Post(ctx, id)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// SetContainer keeps what a platform is publishing a post from, before it is published.
func (s *Store) SetContainer(ctx context.Context, id, container string) error {
	_, err := s.writer.ExecContext(ctx, `UPDATE posts SET container_id = ? WHERE id = ?`, container, id)
	return err
}

// MarkPublished says a post is out.
func (s *Store) MarkPublished(ctx context.Context, id, externalID, permalink string) error {
	now := unix(s.Now())
	_, err := s.writer.ExecContext(ctx,
		`UPDATE posts SET status = ?, external_id = ?, permalink = ?, published_at = ?, updated_at = ?, version = version + 1,
		   retry_at = 0, error = ''
		 WHERE id = ?`, StatusPublished, externalID, permalink, now, now, id)
	return err
}

// MarkFailed says a post did not go out, and why.
func (s *Store) MarkFailed(ctx context.Context, id, why string) error {
	_, err := s.writer.ExecContext(ctx,
		`UPDATE posts SET status = ?, error = ?, retry_at = 0, updated_at = ?, version = version + 1 WHERE id = ?`,
		StatusFailed, truncate(why, 2000), unix(s.Now()), id)
	return err
}

// Retry puts a post back in the queue after an attempt that may work later, held back until at.
func (s *Store) Retry(ctx context.Context, id string, at time.Time, why string) error {
	_, err := s.writer.ExecContext(ctx,
		`UPDATE posts SET status = ?, error = ?, retry_at = ?, updated_at = ?, version = version + 1 WHERE id = ?`,
		StatusQueued, truncate(why, 2000), unix(at), unix(s.Now()), id)
	return err
}

// Recover puts back in the queue every post left being published by a process that stopped,
// and says how many. Each kept its container, so the next attempt finishes it rather than
// publishing it again.
func (s *Store) Recover(ctx context.Context) (int64, error) {
	res, err := s.writer.ExecContext(ctx,
		`UPDATE posts SET status = ?, updated_at = ?, version = version + 1 WHERE status = ?`, StatusQueued, unix(s.Now()), StatusPublishing)
	if err != nil {
		return 0, fmt.Errorf("recover posts: %w", err)
	}
	return res.RowsAffected()
}

// wrap names what was being done, unless the error is a sentence for whoever reads it already.
func wrap(doing string, err error) error {
	if errors.Is(err, ErrInvalid) || errors.Is(err, ErrNotFound) || errors.Is(err, ErrConflict) {
		return err
	}
	return fmt.Errorf("%s: %w", doing, err)
}
