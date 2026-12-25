package articles

import "testing"

func TestCleanKeepsTextAndTakesOutTheRest(t *testing.T) {
	for given, want := range map[string]string{
		`<h2 style="color:red" class="x">Hi</h2><p onclick="x()">A <strong>b</strong></p>`: `<h2>Hi</h2><p>A <strong>b</strong></p>`,
		`<p>a<script>alert(1)</script></p><style>p{}</style>`:                              `<p>a</p>`,
		`<a href="javascript:alert(1)">x</a>`:                                              `x`,
		`<a href="/products/mug">x</a>`:                                                    `<a href="/products/mug">x</a>`,
		`<a href="https://example.com/">x</a>`:                                             `<a href="https://example.com/">x</a>`,
		`<img src="/storage/products/a.jpg" alt="A" onerror="x()">`:                        `<img src="/storage/products/a.jpg" alt="A">`,
		`<iframe src="https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ"></iframe>`:       `<iframe src="https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ"></iframe>`,
		`<iframe src="https://evil.example.com/embed/a"></iframe>`:                         ``,
		`<form action="/"><input name="a"></form>`:                                         ``,
	} {
		if got := Clean(given); got != want {
			t.Errorf("Clean(%s) = %s, want %s", given, got, want)
		}
	}
}
