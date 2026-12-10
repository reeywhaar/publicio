package instagram

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Kinds of Instagram post. Only a post, of one picture or a carousel of several, is published
// so far; stories and reels are named so the interface and the API can say they are coming.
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
	{ID: KindStory, Name: "Story"},
	{ID: KindReel, Name: "Reel"},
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

// Limits are what a post on Instagram can be, for the interface and an agent to check against.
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
	UserTags      int `json:"userTags"`
	Collaborators int `json:"collaborators"`
}

var PostLimits = Limits{
	Caption: CaptionMax, Hashtags: HashtagsMax, Mentions: MentionsMax, AltText: AltTextMax,
	MediaMin: 1, MediaMax: ItemsMax, RatioMin: RatioMin, RatioMax: RatioMax,
	UserTags: UserTagsMax, Collaborators: CollaboratorsMax,
}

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

// Picture is what Check needs of a picture: its size, its description, and the usernames of the
// people tagged on it.
type Picture struct {
	Width   int
	Height  int
	AltText string
	People  []string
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
	caption := post.Caption
	var problems []string
	say := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }
	switch k, ok := kindOf(kind); {
	case !ok:
		say("There is no Instagram %q; a post is a %q.", kind, KindPost)
	case !k.Available:
		say("Publishing a %s on Instagram is not done yet; publish a post.", strings.ToLower(k.Name))
	}
	if n := utf8.RuneCountInString(caption); n > CaptionMax {
		say("The caption is %d characters, and Instagram takes %d.", n, CaptionMax)
	}
	if n := len(hashtag.FindAllString(caption, -1)); n > HashtagsMax {
		say("The caption has %d hashtags, and Instagram takes %d.", n, HashtagsMax)
	}
	if n := len(mention.FindAllString(caption, -1)); n > MentionsMax {
		say("The caption mentions %d accounts, and Instagram takes %d.", n, MentionsMax)
	}
	switch n := len(pictures); {
	case n == 0:
		say("An Instagram post has a picture.")
	case n > ItemsMax:
		say("The post has %d pictures, and an Instagram carousel holds %d.", n, ItemsMax)
	}
	for i, p := range pictures {
		if n := utf8.RuneCountInString(p.AltText); n > AltTextMax {
			say("Picture %d's description is %d characters, and Instagram takes %d.", i+1, n, AltTextMax)
		}
		if n := len(p.People); n > UserTagsMax {
			say("Picture %d has %d people tagged on it, and Instagram takes %d.", i+1, n, UserTagsMax)
		}
		for _, name := range p.People {
			if !username.MatchString(name) {
				say("@%s, tagged on picture %d, is not an Instagram username: letters, digits, periods and underscores, up to 30.", name, i+1)
			}
		}
	}
	if n := len(post.Collaborators); n > CollaboratorsMax {
		say("The post has %d collaborators, and Instagram takes %d.", n, CollaboratorsMax)
	}
	for _, name := range post.Collaborators {
		if !username.MatchString(name) {
			say("@%s, a collaborator, is not an Instagram username: letters, digits, periods and underscores, up to 30.", name)
		}
	}
	if post.Location != "" && !digits.MatchString(post.Location) {
		say("The location is a Facebook Page's id, a number, or its address with the id in it; %q is neither.", post.Location)
	}
	return problems
}
