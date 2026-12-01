package auth

import "testing"

func TestValidAvatarURL(t *testing.T) {
	for _, ok := range []string{"", "/uploads/images/0a1b2c.png", "/uploads/images/abc_DEF-1.webp", "/uploads/images/x.jpg"} {
		if !ValidAvatarURL(ok) {
			t.Errorf("%q should be accepted", ok)
		}
	}
	for _, bad := range []string{
		"https://evil.test/a.png", "javascript:alert(1)", "/uploads/videos/a.mp4", "/uploads/images/../../etc/passwd",
		"/uploads/images/a.svg", "/uploads/images/a.png?x=1", "//evil.test/uploads/images/a.png", "/uploads/images/.png",
	} {
		if ValidAvatarURL(bad) {
			t.Errorf("%q must be rejected", bad)
		}
	}
}
