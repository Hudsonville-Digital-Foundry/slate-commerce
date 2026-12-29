package catalog_test

import (
	"testing"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
)

func TestDescriptionsKeepTheirLooksButNotTheirScripts(t *testing.T) {
	for _, kept := range []string{
		`<div class="tabs" id="specs" style="display:grid" data-tab="1"><p align="center">Soft &amp; warm</p></div>`,
		`<table class="sizes"><tbody><tr><td colspan="2">S</td></tr></tbody></table>`,
		`<a href="/pages/care" target="_blank" rel="noopener">Care</a>`,
		`<iframe src="https://www.youtube.com/embed/abc" width="560" allowfullscreen=""></iframe>`,
		`<img src="https://example.com/a.jpg" srcset="https://example.com/a-2.jpg 2x" alt="A mug" loading="lazy">`,
		`<video src="https://example.com/a.mp4" controls="" playsinline=""></video>`,
	} {
		if shown := catalog.WithoutScripts(kept); shown != kept {
			t.Errorf("%s became %s", kept, shown)
		}
	}

	for written, want := range map[string]string{
		`<p>Mug</p><script>steal()</script>`:                                    "<p>Mug</p>",
		`<p onclick="steal()">Mug</p>`:                                          "<p>Mug</p>",
		`<a href="javascript:steal()">Mug</a>`:                                  "<a>Mug</a>",
		`<iframe srcdoc="<script>steal()</script>"></iframe>`:                   "<iframe></iframe>",
		`<iframe src="data:text/html,hello"></iframe>`:                          "<iframe></iframe>",
		`<svg onload="steal()"></svg><p>Mug</p>`:                                "<p>Mug</p>",
		`<form action="/admin/staff" method="post"><button>Buy</button></form>`: "Buy",
	} {
		if shown := catalog.WithoutScripts(written); shown != want {
			t.Errorf("%s became %s", written, shown)
		}
	}
}
