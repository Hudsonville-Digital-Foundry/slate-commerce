package social

import (
	"net/http"
	"strconv"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/social"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

func pageOf(account models.SocialAccount) string {
	return calendarPath + "/accounts/" + strconv.FormatInt(account.ID, 10)
}

func CreateAccount(r *web.Request) *web.Response {
	return inertia.Render("Admin/Marketing/Social/Connect", inertia.Props{
		"networks": social.Choices(r), "return_address": social.ReturnAddress(r),
	})
}

type accountForm struct {
	Network  string            `json:"network"`
	Settings map[string]string `json:"settings"`
}

func StoreAccount(r *web.Request) *web.Response {
	f, err := r.JSON[accountForm]()
	if err != nil {
		return web.Fail(err)
	}

	account, err := social.Configure(store.Managing(r), models.SocialAccount{Network: f.Network}, f.Settings)
	if err != nil {
		return problems.Fail(err)
	}

	if account.Account == "" {
		return respond.Moved(r, nil, pageOf(account), "Saved. Now sign in.")
	}

	return respond.Moved(r, nil, calendarPath, account.Name+" is connected.")
}

func EditAccount(r *web.Request) *web.Response {
	account, err := model.FromRoute[models.SocialAccount](r, "account")
	if err != nil {
		return web.Fail(err)
	}

	info, _, ok := module.From(r).Network(account.Network)
	if !ok {
		return web.Abort(http.StatusNotFound)
	}

	values, stored := info.Visible(account.Settings.Value)

	return inertia.Render("Admin/Marketing/Social/Account", inertia.Props{
		"account": account, "connected": account.Account != "", "info": info, "values": values, "stored": stored,
		"signs_in": social.SignsIn(r, account), "return_address": social.ReturnAddress(r),
	})
}

func UpdateAccount(r *web.Request) *web.Response {
	account, err := model.FromRoute[models.SocialAccount](r, "account")
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.JSON[accountForm]()
	if err != nil {
		return web.Fail(err)
	}

	_, err = social.Configure(r, account, f.Settings)

	return respond.Saved(r, err, "Saved.")
}

func DestroyAccount(r *web.Request) *web.Response {
	account, err := model.FromRoute[models.SocialAccount](r, "account")
	if err != nil {
		return web.Fail(err)
	}

	return respond.Moved(r, social.Remove(r, account), calendarPath, account.Name+" is disconnected. What you posted stays there.")
}

// CreateSignIn sends the owner to the network.
func CreateSignIn(r *web.Request) *web.Response {
	account, err := model.FromRoute[models.SocialAccount](r, "account")
	if err != nil {
		return web.Fail(err)
	}

	address, err := social.StartSignIn(r, account)
	if err != nil {
		return problems.Fail(err)
	}

	return web.Redirect(address)
}

// StoreSignIn is where the network sends the owner back to.
func StoreSignIn(r *web.Request) *web.Response {
	account, err := social.FinishSignIn(r, r.URL.Query())
	if err != nil {
		if account.ID == 0 {
			return web.Fail(err)
		}

		inertia.Flash(r, "problem", err.Error())

		return web.Redirect(pageOf(account))
	}

	return respond.Moved(r, nil, calendarPath, "Signed in. Slate can post for you now.")
}
