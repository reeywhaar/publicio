package ids

import "testing"

func TestAnIdIsReadBackAsTypedFromAnotherScreen(t *testing.T) {
	id := New()
	if len(id) != Len {
		t.Fatalf("minted %q", id)
	}
	for _, typed := range []string{"8QW4TZ9K", "8qw4-tz9k", " 8qw4 tz9k ", "8qw4tz9k"} {
		got, err := Normalize(typed)
		if err != nil || got != "8qw4tz9k" {
			t.Fatalf("%q read as %q, %v", typed, got, err)
		}
	}
	if got, _ := Normalize("O1lIabcd"); got != "0111abcd" {
		t.Fatalf("the letters that look like digits read as %q", got)
	}
	for _, bad := range []string{"8qw4tz9", "8qw4tz9kk", "8qw4tz9u", "12"} {
		if _, err := Normalize(bad); err == nil {
			t.Fatalf("%q was read as an id", bad)
		}
	}
}
