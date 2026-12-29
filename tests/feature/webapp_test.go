package feature_test

import (
	"encoding/json"
	"testing"

	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

func TestStaffCanInstallTheAdmin(t *testing.T) {
	client := tests.New(t)

	res := client.Get("/admin/app.webmanifest").AssertOK().AssertHeader("Content-Type", "application/manifest+json")
	var app struct {
		Name     string
		StartURL string `json:"start_url"`
		Scope    string
		Icons    []struct{ Src string }
	}
	must(t, json.Unmarshal([]byte(res.Body), &app))
	if app.Name == "" || app.StartURL != "/admin" || app.Scope != "/admin" || len(app.Icons) != 3 {
		t.Errorf("the manifest is %+v", app)
	}

	client.Get("/admin/worker.js").AssertOK().AssertHeader("Service-Worker-Allowed", "/admin").AssertSee("respondWith")
	// Browsers leave out cookies without this, and a sign-in in front of the
	// admin, such as Cloudflare's, then keeps the manifest from them...
	client.Get("/admin/login").AssertOK().AssertSee("app.webmanifest\" crossorigin=\"use-credentials\"")
}
