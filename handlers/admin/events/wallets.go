package events

import (
	"io"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/events"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// largestKey is far more than a certificate or a key takes.
const largestKey = 64 << 10

func EditWallets(r *web.Request) *web.Response {
	linked, err := events.LinkedWallets(r, store.Managed(r).ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Events/Wallets", inertia.Props{"linked": linked})
}

func ShowAppleRequest(r *web.Request) *web.Response {
	request, err := events.AppleRequest(r, store.Managed(r))
	if err != nil {
		return web.Fail(err)
	}

	return web.Text(string(request)).WithHeader("Content-Type", "application/pkcs10").
		WithHeader("Content-Disposition", `attachment; filename="slate.certSigningRequest"`).WithHeader("Cache-Control", "private, no-store")
}

type appleForm struct {
	Certificate *web.Upload `json:"certificate"`
}

func UpdateApple(r *web.Request) *web.Response {
	f, err := r.Bind[appleForm]()
	if err != nil {
		return web.Fail(err)
	}

	file, err := read(f.Certificate, "certificate")
	if err != nil {
		return problems.Fail(err)
	}

	return respond.Saved(r, events.LinkApple(r, store.Managed(r).ID, file), "Linked. Tickets have a button for Apple Wallet now.")
}

func DestroyApple(r *web.Request) *web.Response {
	return respond.Saved(r, events.UnlinkApple(r, store.Managed(r).ID), "Unlinked.")
}

type googleForm struct {
	Issuer string      `json:"issuer"`
	Key    *web.Upload `json:"key"`
}

func UpdateGoogle(r *web.Request) *web.Response {
	f, err := r.Bind[googleForm]()
	if err != nil {
		return web.Fail(err)
	}

	file, err := read(f.Key, "key")
	if err != nil {
		return problems.Fail(err)
	}

	return respond.Saved(r, events.LinkGoogle(r, store.Managed(r).ID, f.Issuer, file), "Linked. Tickets have a button for Google Wallet now.")
}

func DestroyGoogle(r *web.Request) *web.Response {
	return respond.Saved(r, events.UnlinkGoogle(r, store.Managed(r).ID), "Unlinked.")
}

func read(upload *web.Upload, field string) ([]byte, error) {
	if upload == nil {
		return nil, &events.Problem{Field: field, Message: "Choose a file."}
	}

	file, err := upload.Open()
	if err != nil {
		return nil, err
	}
	defer file.Close()

	return io.ReadAll(io.LimitReader(file, largestKey))
}
