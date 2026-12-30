// Package webapp lets staff install the admin on a phone or a computer.
package webapp

import (
	"encoding/json"
	"strings"

	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/resources"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

type manifest struct {
	ID              string     `json:"id"`
	Name            string     `json:"name"`
	ShortName       string     `json:"short_name"`
	Description     string     `json:"description"`
	Lang            string     `json:"lang"`
	StartURL        string     `json:"start_url"`
	Scope           string     `json:"scope"`
	Display         string     `json:"display"`
	BackgroundColor string     `json:"background_color"`
	ThemeColor      string     `json:"theme_color"`
	Icons           []icon     `json:"icons"`
	Shortcuts       []shortcut `json:"shortcuts"`
}

type icon struct {
	Src     string `json:"src"`
	Sizes   string `json:"sizes"`
	Type    string `json:"type"`
	Purpose string `json:"purpose,omitempty"`
}

type shortcut struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// IsStaffPage tells the pages of the admin from those that shoppers see, who
// shouldn't be asked to install it.
func IsStaffPage(component string) bool {
	switch component {
	case "Login", "SecondStep", "ForgotPassword", "ChoosePassword", "FirstAccount", "SetUpSecondStep", "ConnectAssistant", "CheckIn":
		return true
	}

	return strings.HasPrefix(component, "Admin/")
}

// ShowManifest tells browsers how the installed admin looks. The shop has the
// same address, so the app is only about /admin.
func ShowManifest(r *web.Request) *web.Response {
	name := store.From(r).Name

	body, err := json.Marshal(manifest{
		ID:              "/admin",
		Name:            name,
		ShortName:       name,
		Description:     "Orders, products, and stock of " + name,
		Lang:            "en",
		StartURL:        "/admin",
		Scope:           "/admin",
		Display:         "standalone",
		BackgroundColor: "#f6f7f5",
		ThemeColor:      "#ffffff",
		Icons: []icon{
			{Src: "/slate-icon-192.png", Sizes: "192x192", Type: "image/png"},
			{Src: "/slate-icon-512.png", Sizes: "512x512", Type: "image/png"},
			{Src: "/slate-icon-maskable.png", Sizes: "512x512", Type: "image/png", Purpose: "maskable"},
		},
		Shortcuts: []shortcut{
			{Name: "Orders", URL: "/admin/orders"},
			{Name: "Products", URL: "/admin/products"},
			{Name: "Inventory", URL: "/admin/inventory"},
		},
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.Text(string(body)).WithHeader("Content-Type", "application/manifest+json").WithHeader("Cache-Control", "no-cache")
}

// ShowWorker is the script that says so when the admin opens without internet.
func ShowWorker(*web.Request) *web.Response {
	return web.Text(resources.AdminWorker).
		WithHeader("Content-Type", "text/javascript; charset=utf-8").
		WithHeader("Cache-Control", "no-cache").
		// The script is in /admin/, which doesn't cover the page at /admin itself.
		WithHeader("Service-Worker-Allowed", "/admin")
}
