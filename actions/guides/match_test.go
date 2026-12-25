package guides

import "testing"

func TestGuidesFitTheDeviceAndThenTheProblem(t *testing.T) {
	for _, c := range []struct {
		known, about, device, problem string
		fits                          bool
	}{
		{"Nintendo Switch", "", "Nintendo Switch OLED", "", true},
		{"Nintendo Switch", "", "switch", "", true},
		{"Nintendo Switch", "joystick drift", "Nintendo DS", "joystick drift", false},
		{"Nintendo Switch", "", "", "joystick", false},
		{"", "liquid damage", "Any phone", "Liquid was spilled", true},
		{"", "liquid damage", "Any phone", "The screen is cracked", false},
	} {
		if got := score(c.known, c.about, c.device, c.problem) > 0; got != c.fits {
			t.Errorf("a guide for %q about %q fits %q with %q: %t", c.known, c.about, c.device, c.problem, got)
		}
	}

	if score("Nintendo Switch", "joystick drift", "Nintendo Switch", "joystick drifts") <= score("Nintendo Switch", "cracked screen", "Nintendo Switch", "joystick drifts") {
		t.Error("the guide about the problem doesn't come first")
	}
}
