package instagram

import (
	"math"
	"strings"
	"testing"
)

func TestAPostInstagramTakesHasNoProblems(t *testing.T) {
	if got := Check(KindPost, []Picture{{Width: 1080, Height: 1350}, {Width: 1080, Height: 1080}}, Extras{Caption: "A morning #coffee with @friend"}); len(got) != 0 {
		t.Fatalf("problems: %v", got)
	}
}

func TestEverythingInstagramWouldRefuseIsSaid(t *testing.T) {
	caption := strings.Repeat("#tag ", 31) + strings.Repeat("x", CaptionMax)
	got := Check(KindPost, []Picture{{Width: 1000, Height: 2000}}, Extras{Caption: caption})
	want := []string{"characters", "hashtags"}
	if len(got) != len(want) {
		t.Fatalf("problems: %v", got)
	}
	for i, w := range want {
		if !strings.Contains(got[i], w) {
			t.Fatalf("problem %d is %q, want it to say %q", i, got[i], w)
		}
	}
}

func TestAStoryIsOnePictureOrVideoWithNothingElseAndAReelOneVideo(t *testing.T) {
	video := Picture{Width: 1080, Height: 1920, Video: true, DurationMs: 15_000, Bytes: 20 << 20}
	for name, c := range map[string]struct {
		kind     string
		pictures []Picture
		post     Extras
		problems int
	}{
		"a story's video":   {KindStory, []Picture{video}, Extras{}, 0},
		"a story's picture": {KindStory, []Picture{{Width: 1080, Height: 1920}}, Extras{}, 0},
		"a reel": {KindReel, []Picture{video}, Extras{
			Caption: "Spring #sale", Location: "123456789", Collaborators: []string{"friend"}, AIGenerated: true,
		}, 0},
		// A caption, two videos, a collaborator, a location and the AI label: none of which a
		// story takes.
		"a story with everything": {KindStory, []Picture{video, video}, Extras{
			Caption: "Hi", Collaborators: []string{"friend"}, Location: "123456789", AIGenerated: true,
		}, 5},
		"a reel of a picture":   {KindReel, []Picture{{Width: 1080, Height: 1920}}, Extras{}, 1},
		"a post of a video":     {KindPost, []Picture{video}, Extras{}, 1},
		"a reel with nothing":   {KindReel, nil, Extras{}, 1},
		"a story a minute long": {KindStory, []Picture{{Width: 1080, Height: 1920, Video: true, DurationMs: 61_000}}, Extras{}, 1},
		"a reel a minute long":  {KindReel, []Picture{{Width: 1080, Height: 1920, Video: true, DurationMs: 61_000}}, Extras{}, 0},
		"a reel of two seconds": {KindReel, []Picture{{Width: 1080, Height: 1920, Video: true, DurationMs: 2_000}}, Extras{}, 1},
		"a reel in 4K":          {KindReel, []Picture{{Width: 2160, Height: 3840, Video: true, DurationMs: 9_000}}, Extras{}, 1},
		"a reel of 400 MB":      {KindReel, []Picture{{Width: 1080, Height: 1920, Video: true, DurationMs: 9_000, Bytes: 400 << 20}}, Extras{}, 1},
		"a reel of no length":   {KindReel, []Picture{{Width: 1080, Height: 1920, Video: true}}, Extras{}, 1},
		"people on a reel":      {KindReel, []Picture{{Width: 1080, Height: 1920, Video: true, DurationMs: 9_000, People: []string{"a"}}}, Extras{}, 1},
		"people on a story":     {KindStory, []Picture{{Width: 1080, Height: 1920, People: []string{"a"}}}, Extras{}, 0},
	} {
		if got := Check(c.kind, c.pictures, c.post); len(got) != c.problems {
			t.Fatalf("%s: %d problems, want %d: %q", name, len(got), c.problems, got)
		}
	}
}

func TestAnEmailAddressIsNotAMention(t *testing.T) {
	caption := strings.Repeat("write to me@example.com ", 25)
	if got := Check(KindPost, []Picture{{Width: 1080, Height: 1080}}, Extras{Caption: caption}); len(got) != 0 {
		t.Fatalf("problems: %v", got)
	}
}

func TestAPostIsPublishedInItsCoversShapeWithinWhatInstagramTakes(t *testing.T) {
	for _, c := range []struct {
		w, h int
		want float64
	}{{1080, 1080, 1}, {1000, 2000, RatioMin}, {3000, 1000, RatioMax}, {1080, 1350, 0.8}} {
		if got := Shape(c.w, c.h); got != c.want {
			t.Errorf("a cover of %d by %d is published as %v, want %v", c.w, c.h, got, c.want)
		}
	}
}

func TestAPictureIsCutAboutItsMiddleOnlyWhenItIsNotInShape(t *testing.T) {
	for _, c := range []struct {
		w, h         int
		shape        float64
		wantW, wantH int
	}{
		{1440, 2793, RatioMin, 1440, 1800},
		{3000, 1000, RatioMax, 1910, 1000},
		{1080, 1350, RatioMin, 1080, 1350},
		{1080, 1351, RatioMin, 1080, 1351},
		{1080, 1080, RatioMin, 1080, 1350 * 1080 / 1350},
	} {
		w, h := CropTo(c.w, c.h, c.shape)
		if c.w == 1080 && c.h == 1080 {
			// A square in a carousel of 4:5 is the cover's shape too: cut to 864 by 1080.
			c.wantW, c.wantH = 864, 1080
		}
		if w != c.wantW || h != c.wantH {
			t.Errorf("%d by %d in %v is cut to %d by %d, want %d by %d", c.w, c.h, c.shape, w, h, c.wantW, c.wantH)
		}
	}
}

func TestPeopleCollaboratorsAndALocationAreHeldToWhatInstagramTakes(t *testing.T) {
	many := make([]string, UserTagsMax+1)
	for i := range many {
		many[i] = "friend" + strings.Repeat("x", i%3)
	}
	fine := Extras{Collaborators: []string{"a.studio", "b_studio"}, Location: "123456789"}
	if got := Check(KindPost, []Picture{{Width: 1080, Height: 1080, People: []string{"friend", "other.one"}}}, fine); len(got) != 0 {
		t.Fatalf("a post Instagram takes: %v", got)
	}
	got := Check(KindPost, []Picture{{Width: 1080, Height: 1080, People: append(many, "not a name")}},
		Extras{Collaborators: []string{"a", "b", "c", "d"}, Location: "Lisbon"})
	if len(got) != 4 {
		t.Fatalf("problems: %q", got)
	}
}

func TestALocationIsReadFromAPagesAddress(t *testing.T) {
	for in, want := range map[string]string{
		"108012345678901": "108012345678901",
		" https://www.facebook.com/profile.php?id=61550000000001 ": "61550000000001",
		"https://www.facebook.com/pages/Lisbon-Cafe/123456789012":  "123456789012",
		"https://www.facebook.com/Lisbon-Cafe-123456789012/":       "123456789012",
		"https://www.facebook.com/lisboncafe":                      "https://www.facebook.com/lisboncafe",
		"Lisbon":                                                   "Lisbon",
	} {
		if got := LocationID(in); got != want {
			t.Fatalf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestATagIsWhereItWasInWhatIsLeftOfThePicture(t *testing.T) {
	// A tall picture cut to 4:5 keeps its middle 1440 by 1800 of 2793: a point at its middle stays
	// there, one at the cut top edge goes to 0, and one cut away goes to the nearest edge.
	for _, c := range []struct{ y, want float64 }{{0.5, 0.5}, {496.5 / 2793, 0}, {0.01, 0}, {0.99, 1}} {
		x, y := TagAt(0.25, c.y, 1440, 2793, 0.8)
		if x != 0.25 || math.Abs(y-c.want) > 0.001 {
			t.Fatalf("y %v landed at %v, %v; want %v", c.y, x, y, c.want)
		}
	}
	if x, y := TagAt(0.3, 0.7, 1080, 1080, 1); x != 0.3 || y != 0.7 {
		t.Fatalf("a picture in shape moved its tag: %v, %v", x, y)
	}
}
