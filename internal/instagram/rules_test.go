package instagram

import (
	"strings"
	"testing"
)

func TestAPostInstagramTakesHasNoProblems(t *testing.T) {
	if got := Check(KindPost, "A morning #coffee with @friend", []Picture{{Width: 1080, Height: 1350}, {Width: 1080, Height: 1080}}); len(got) != 0 {
		t.Fatalf("problems: %v", got)
	}
}

func TestEverythingInstagramWouldRefuseIsSaid(t *testing.T) {
	caption := strings.Repeat("#tag ", 31) + strings.Repeat("x", CaptionMax)
	got := Check(KindPost, caption, []Picture{{Width: 1000, Height: 2000}})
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

func TestAStoryIsNamedButNotPublishedYet(t *testing.T) {
	got := Check(KindStory, "", []Picture{{Width: 1080, Height: 1080}})
	if len(got) != 1 || !strings.Contains(got[0], "not done yet") {
		t.Fatalf("problems: %v", got)
	}
}

func TestAnEmailAddressIsNotAMention(t *testing.T) {
	caption := strings.Repeat("write to me@example.com ", 25)
	if got := Check(KindPost, caption, []Picture{{Width: 1080, Height: 1080}}); len(got) != 0 {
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
