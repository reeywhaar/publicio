package instagram

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Kinds of Instagram post: a post, of one picture or a carousel of several; a story, of one
// picture or one video, gone in a day; and a reel, of one video.
const (
	KindPost  = "post"
	KindStory = "story"
	KindReel  = "reel"
)

// Kind is a kind of post, and whether it can be published yet.
type Kind struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Available bool   `json:"available"`
}

// Kinds are Instagram's, in the order they are offered.
var Kinds = []Kind{
	{ID: KindPost, Name: "Post", Available: true},
	{ID: KindStory, Name: "Story", Available: true},
	{ID: KindReel, Name: "Reel", Available: true},
}

// What Instagram takes in a post. See docs/instagram.md.
const (
	CaptionMax  = 2200
	HashtagsMax = 30
	MentionsMax = 20
	AltTextMax  = 1000
	// ItemsMax is the most pictures a carousel holds; one picture is a post of its own.
	ItemsMax = 20
	// UserTagsMax is the most people tagged on one picture; CollaboratorsMax the most accounts
	// invited to share a post.
	UserTagsMax      = 20
	CollaboratorsMax = 3
	// RatioMin and RatioMax are width over height: 4:5 upright to 1.91:1 across.
	RatioMin = 0.8
	RatioMax = 1.91
)

// Shape is the shape, width over height, a post's pictures are published in: the cover's, brought
// within 4:5 upright to 1.91:1 across. Instagram crops a carousel to its cover's shape, and a
// picture outside the range it does not take at all, so every picture is cut to this one first,
// and published as it will be seen.
func Shape(coverWidth, coverHeight int) float64 {
	if coverHeight == 0 {
		return 1
	}
	return min(max(float64(coverWidth)/float64(coverHeight), RatioMin), RatioMax)
}

// CropTo is the size of the middle of a width by height picture in a shape: the picture's own
// when it is in that shape already, to within what nobody would see.
func CropTo(width, height int, shape float64) (int, int) {
	r := float64(width) / float64(height)
	switch {
	case r > shape*1.005:
		return max(1, int(float64(height)*shape+0.5)), height
	case r < shape/1.005:
		return width, max(1, int(float64(width)/shape+0.5))
	}
	return width, height
}

func kindOf(id string) (Kind, bool) {
	for _, k := range Kinds {
		if k.ID == id {
			return k, true
		}
	}
	return Kind{}, false
}

// Limits are what a post of a kind can be, for the interface and an agent to check against.
type Limits struct {
	Caption  int     `json:"caption"`
	Hashtags int     `json:"hashtags"`
	Mentions int     `json:"mentions"`
	AltText  int     `json:"altText"`
	MediaMin int     `json:"mediaMin"`
	MediaMax int     `json:"mediaMax"`
	RatioMin float64 `json:"ratioMin"`
	RatioMax float64 `json:"ratioMax"`
	// UserTags is the most people tagged on a picture, Collaborators the most on a post.
	UserTags      int  `json:"userTags"`
	Collaborators int  `json:"collaborators"`
	Location      bool `json:"location"`
	// AILabel is whether it can be labelled as made with AI.
	AILabel bool `json:"aiLabel"`
	// Images and Videos are whether it takes pictures and videos.
	Images bool `json:"images"`
	Videos bool `json:"videos"`
	// A video's length in seconds, its size in bytes, and its width in pixels, at most.
	DurationMin   float64 `json:"durationMin"`
	DurationMax   float64 `json:"durationMax"`
	VideoBytesMax int64   `json:"videoBytesMax"`
	VideoWidthMax int     `json:"videoWidthMax"`
}

// PostLimits are a post's: pictures, cropped to within 4:5 and 1.91:1.
var PostLimits = Limits{
	Caption: CaptionMax, Hashtags: HashtagsMax, Mentions: MentionsMax, AltText: AltTextMax,
	MediaMin: 1, MediaMax: ItemsMax, RatioMin: RatioMin, RatioMax: RatioMax,
	UserTags: UserTagsMax, Collaborators: CollaboratorsMax, Location: true, AILabel: true, Images: true,
}

// StoryLimits are a story's: one picture or one video, with no caption, collaborators, location
// or AI label, as Instagram takes none on a story.
var StoryLimits = Limits{
	MediaMin: 1, MediaMax: 1, RatioMin: 0.1, RatioMax: 10, UserTags: UserTagsMax,
	Images: true, Videos: true, DurationMin: 3, DurationMax: 60, VideoBytesMax: 100 << 20, VideoWidthMax: 1920,
}

// ReelLimits are a reel's: one video, with a caption, collaborators, a location and the AI label.
var ReelLimits = Limits{
	Caption: CaptionMax, Hashtags: HashtagsMax, Mentions: MentionsMax,
	MediaMin: 1, MediaMax: 1, RatioMin: 0.01, RatioMax: 10, Collaborators: CollaboratorsMax, Location: true,
	AILabel: true, Videos: true, DurationMin: 3, DurationMax: 15 * 60, VideoBytesMax: 300 << 20, VideoWidthMax: 1920,
}

// KindLimits are each kind's.
var KindLimits = map[string]Limits{KindPost: PostLimits, KindStory: StoryLimits, KindReel: ReelLimits}

var (
	hashtag = regexp.MustCompile(`(?:^|[^\p{L}\p{N}_&])#[\p{L}\p{N}_]+`)
	mention = regexp.MustCompile(`(?:^|[^\p{L}\p{N}_.])@[\p{L}\p{N}_.]+`)
	// username is an Instagram username, in the lowercase it is kept in.
	username = regexp.MustCompile(`^[a-z0-9._]{1,30}$`)
	digits   = regexp.MustCompile(`^[0-9]+$`)
	// pageSuffix is a Facebook Page's id at the end of the name in an address of the old kind:
	// facebook.com/Some-Place-123456789.
	pageSuffix = regexp.MustCompile(`-([0-9]{6,})$`)
)

// Picture is what Check needs of a picture or a video: its size, its description, the usernames
// of the people tagged on it, and a video's length and bytes.
type Picture struct {
	Width      int
	Height     int
	AltText    string
	People     []string
	Video      bool
	DurationMs int64
	Bytes      int64
}

// LocationID is a place as Instagram takes it, a Facebook Page's id, from what somebody pasted:
// the id itself, or the address of the Page with its id in it. Anything else comes back as it
// was, for Check to say what it is not.
func LocationID(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || digits.MatchString(s) {
		return s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return s
	}
	if id := u.Query().Get("id"); digits.MatchString(id) {
		return id
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i := len(parts) - 1; i >= 0; i-- {
		if digits.MatchString(parts[i]) {
			return parts[i]
		}
		if m := pageSuffix.FindStringSubmatch(parts[i]); m != nil {
			return m[1]
		}
	}
	return s
}

// TagAt is where a point of a width by height picture, from 0 to 1 across and down, lands in the
// picture cut to a shape about its middle, as it is published: the point Instagram is told. One in
// what is cut away is moved to the nearest edge of what is left.
func TagAt(x, y float64, width, height int, shape float64) (float64, float64) {
	cw, ch := CropTo(width, height, shape)
	left, top := float64(width-cw)/2, float64(height-ch)/2
	at := func(v float64) float64 { return min(max(v, 0), 1) }
	return at((x*float64(width) - left) / float64(cw)), at((y*float64(height) - top) / float64(ch))
}

// Check says everything that keeps a post from being published on Instagram, in sentences, or
// nothing when it can be.
func Check(kind string, pictures []Picture, post Extras) []string {
	var problems []string
	say := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }
	k, ok := kindOf(kind)
	if !ok {
		say("There is no Instagram %q: a post, a story or a reel.", kind)
		return problems
	}
	lim := KindLimits[k.ID]
	what := strings.ToLower(k.Name)
	caption := post.Caption
	switch {
	case lim.Caption == 0 && strings.TrimSpace(caption) != "":
		say("A %s has no caption.", what)
	default:
		if n := utf8.RuneCountInString(caption); n > lim.Caption {
			say("The caption is %d characters, and Instagram takes %d.", n, lim.Caption)
		}
		if n := len(hashtag.FindAllString(caption, -1)); n > lim.Hashtags {
			say("The caption has %d hashtags, and Instagram takes %d.", n, lim.Hashtags)
		}
		if n := len(mention.FindAllString(caption, -1)); n > lim.Mentions {
			say("The caption mentions %d accounts, and Instagram takes %d.", n, lim.Mentions)
		}
	}
	switch n := len(pictures); {
	case n == 0 && k.ID == KindReel:
		say("A reel has a video.")
	case n == 0 && k.ID == KindStory:
		say("A story has a picture or a video.")
	case n == 0:
		say("An Instagram post has a picture.")
	case n > lim.MediaMax && lim.MediaMax == 1:
		say("A %s has one %s, and this has %d.", what, map[bool]string{true: "picture or video", false: "video"}[lim.Images], n)
	case n > lim.MediaMax:
		say("The post has %d pictures, and an Instagram carousel holds %d.", n, lim.MediaMax)
	}
	for i, p := range pictures {
		switch {
		case p.Video && !lim.Videos:
			say("A post is pictures. Post a video as a reel.")
			continue
		case !p.Video && !lim.Images:
			say("A reel is a video, not a picture.")
			continue
		}
		if p.Video {
			problems = append(problems, checkVideo(lim, p)...)
		}
		if n := utf8.RuneCountInString(p.AltText); lim.AltText > 0 && n > lim.AltText {
			say("Picture %d's description is %d characters, and Instagram takes %d.", i+1, n, lim.AltText)
		}
		if len(p.People) > 0 && lim.UserTags == 0 {
			say("Tagging people on a %s isn't supported yet.", what)
		} else if n := len(p.People); n > lim.UserTags {
			say("Picture %d has %d people tagged on it, and Instagram takes %d.", i+1, n, lim.UserTags)
		}
		for _, name := range p.People {
			if !username.MatchString(name) {
				say("@%s, tagged on picture %d, is not an Instagram username: letters, digits, periods and underscores, up to 30.", name, i+1)
			}
		}
	}
	switch n := len(post.Collaborators); {
	case n > 0 && lim.Collaborators == 0:
		say("A %s has no collaborators.", what)
	case n > lim.Collaborators:
		say("The post has %d collaborators, and Instagram takes %d.", n, lim.Collaborators)
	}
	for _, name := range post.Collaborators {
		if !username.MatchString(name) {
			say("@%s, a collaborator, is not an Instagram username: letters, digits, periods and underscores, up to 30.", name)
		}
	}
	switch {
	case post.Location != "" && !lim.Location:
		say("A %s has no location.", what)
	case post.Location != "" && !digits.MatchString(post.Location):
		say("The location is a Facebook Page's id, a number, or its address with the id in it; %q is neither.", post.Location)
	}
	if post.AIGenerated && !lim.AILabel {
		say("A %s has no AI label.", what)
	}
	return problems
}

// checkVideo is what Instagram would refuse of a video: its length, its size, its width and its
// shape. What it is encoded with is not read here; Instagram says when it will not take that.
func checkVideo(lim Limits, p Picture) []string {
	var out []string
	say := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	seconds := float64(p.DurationMs) / 1000
	switch {
	case p.DurationMs == 0:
		say("The video's length couldn't be read.")
	case seconds < lim.DurationMin:
		say("The video is %.1f seconds, and Instagram takes %g or more.", seconds, lim.DurationMin)
	case seconds > lim.DurationMax:
		say("The video is %s long, and Instagram takes up to %s.", length(seconds), length(lim.DurationMax))
	}
	if p.Bytes > lim.VideoBytesMax {
		say("The video is %d MB, and Instagram takes up to %d MB.", p.Bytes>>20, lim.VideoBytesMax>>20)
	}
	if p.Width > lim.VideoWidthMax {
		say("The video is %d pixels wide, and Instagram takes up to %d. Export it at 1080p.", p.Width, lim.VideoWidthMax)
	}
	if p.Height > 0 {
		if r := float64(p.Width) / float64(p.Height); r < lim.RatioMin || r > lim.RatioMax {
			say("The video's shape is outside what Instagram takes.")
		}
	}
	return out
}

// length is seconds as minutes and seconds: 1:05, 15:00.
func length(seconds float64) string {
	s := int(seconds + 0.5)
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}
