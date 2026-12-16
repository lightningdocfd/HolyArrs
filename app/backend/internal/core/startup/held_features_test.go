package startup

import (
	"slices"
	"testing"
)

func TestHeldFeaturesAreOffByDefault(t *testing.T) {
	RegisterHeldFeatures()
	t.Setenv("HOLYARRS_FLAGS", "")
	for _, n := range HeldFeatures() {
		if FeatureOn(n) {
			t.Errorf("%s is on with no switches set", n)
		}
	}
	if got := FeaturesOff(); !slices.Equal(got, HeldFeatures()) {
		t.Errorf("FeaturesOff() = %v, want every held feature %v", got, HeldFeatures())
	}
}

func TestSwitchTurnsOneFeatureOn(t *testing.T) {
	RegisterHeldFeatures()
	t.Setenv("HOLYARRS_FLAGS", "music_rows_v2, ai_apps ,go_back")
	if !FeatureOn(AIApps) || !FeatureOn(GoBack) {
		t.Fatal("listed switches are not on")
	}
	if FeatureOn(RowTitleStats) {
		t.Fatal("an unlisted switch is on")
	}
	if got := FeaturesOff(); slices.Contains(got, AIApps) || !slices.Contains(got, RowTitleStats) || len(got) != len(HeldFeatures())-2 {
		t.Errorf("FeaturesOff() = %v", got)
	}
}

// Subtitle sites and subtitle searching ship on in 1.1.1, so they are no
// longer held back.
func TestSubtitleSitesAreNotHeld(t *testing.T) {
	RegisterHeldFeatures()
	t.Setenv("HOLYARRS_FLAGS", "")
	if slices.Contains(HeldFeatures(), "subtitle_sites") || slices.Contains(FeaturesOff(), "subtitle_sites") {
		t.Fatalf("subtitle sites are still held back: %v", HeldFeatures())
	}
}

// Every Alert channel is proven end to end, so none is held back: the web
// app shows them all with no switch set.
func TestAlertChannelsAreNotHeld(t *testing.T) {
	RegisterHeldFeatures()
	t.Setenv("HOLYARRS_FLAGS", "")
	if slices.Contains(HeldFeatures(), "alert_channels_more") || slices.Contains(FeaturesOff(), "alert_channels_more") {
		t.Fatalf("alert channels are still held back: %v", HeldFeatures())
	}
}

// Trakt lists, the Trakt key and the VIP token ship on, so no switch is
// needed for them.
func TestTraktListsAreNotHeld(t *testing.T) {
	RegisterHeldFeatures()
	t.Setenv("HOLYARRS_FLAGS", "")
	if slices.Contains(HeldFeatures(), "trakt_lists") || slices.Contains(FeaturesOff(), "trakt_lists") {
		t.Fatalf("Trakt lists are still held back: %v", HeldFeatures())
	}
}

// IRC announce Sources stay off until the switch is listed, and listing it
// turns on that one feature only.
func TestIRCAnnounceIsHeld(t *testing.T) {
	RegisterHeldFeatures()
	t.Setenv("HOLYARRS_FLAGS", "")
	if !slices.Contains(HeldFeatures(), IRCAnnounce) || FeatureOn(IRCAnnounce) {
		t.Fatalf("irc_announce is not held back: %v", HeldFeatures())
	}
	t.Setenv("HOLYARRS_FLAGS", "irc_announce")
	if !FeatureOn(IRCAnnounce) || FeatureOn(AIApps) {
		t.Fatal("the irc_announce switch did not turn on exactly one feature")
	}
}
