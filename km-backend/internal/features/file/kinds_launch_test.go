package file

import (
	"testing"

	"km-backend/internal/config"
)

// Video and story uploads are refused until their launch switch is on
func TestKindLaunched(t *testing.T) {
	off := &config.Config{}
	for _, k := range []string{"feed_video", "story_image", "story_video"} {
		if kindLaunched(off, k) {
			t.Errorf("%s allowed with its feature off", k)
		}
	}
	if !kindLaunched(off, "feed_image") || !kindLaunched(off, "avatar") {
		t.Error("everyday uploads must not depend on the switches")
	}
	on := &config.Config{VideoPostsEnabled: true, StoriesEnabled: true}
	for _, k := range []string{"feed_video", "story_image", "story_video"} {
		if !kindLaunched(on, k) {
			t.Errorf("%s refused with its feature on", k)
		}
	}
	if kindLaunched(&config.Config{VideoPostsEnabled: true}, "story_video") {
		t.Error("story videos follow ENABLE_STORIES, not ENABLE_VIDEO_POSTS")
	}
}
