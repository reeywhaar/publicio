package instagram

import (
	"fmt"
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
}

var PostLimits = Limits{
	Caption: CaptionMax, Hashtags: HashtagsMax, Mentions: MentionsMax, AltText: AltTextMax,
	MediaMin: 1, MediaMax: ItemsMax, RatioMin: RatioMin, RatioMax: RatioMax,
}

var (
	hashtag = regexp.MustCompile(`(?:^|[^\p{L}\p{N}_&])#[\p{L}\p{N}_]+`)
	mention = regexp.MustCompile(`(?:^|[^\p{L}\p{N}_.])@[\p{L}\p{N}_.]+`)
)

// Picture is what Check needs of a picture: its size.
type Picture struct {
	Width   int
	Height  int
	AltText string
}

// Check says everything that keeps a post from being published on Instagram, in sentences, or
// nothing when it can be.
func Check(kind, caption string, pictures []Picture) []string {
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
	}
	return problems
}
