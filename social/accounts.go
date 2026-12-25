package social

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/network"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	signInState = "sign_in_state"

	// checkEvery is well within the 60 days that some sign-ins last.
	checkEvery = 7 * 24 * time.Hour
	checkAgain = time.Hour
	checkLease = 10 * time.Minute
)

// Configure saves what the owner filled in about an account, and adds it when
// the ID is zero. An empty secret keeps the one that is stored.
func Configure(ctx context.Context, account models.SocialAccount, values map[string]string) (models.SocialAccount, error) {
	info, found, ok := module.From(ctx).Network(account.Network)
	if !ok {
		return account, &Problem{"network", "Choose a network."}
	}

	if account.ID == 0 {
		account.StoreID = store.From(ctx).ID
	}

	settings, err := info.Fill(account.Settings.Value, values)
	if problem, ok := errors.AsType[*module.Problem](err); ok {
		return account, &Problem{"settings." + problem.Key, problem.Message}
	}

	secrets := maps.Clone(account.Secrets.Value)
	if secrets == nil {
		secrets = map[string]string{}
	}

	client := found.Open(&network.Account{Settings: settings, Secrets: secrets, Store: func(_ context.Context, changed map[string]string) error {
		secrets = changed

		return nil
	}})
	_, signsIn := client.(network.Authorizer)

	name, theirs, problem := cmp.Or(account.Name, info.Name), account.Account, account.Problem
	checkAt := account.CheckAt

	if !signsIn {
		profile, err := client.Check(ctx)
		if err != nil {
			return account, &Problem{"settings", "These settings don't work: " + explain(err)}
		}

		if theirs != "" && theirs != profile.ID {
			return account, &Problem{"settings", "This is another account than before. Add it as a new one instead."}
		}

		if err := free(ctx, account, profile); err != nil {
			return account, err
		}

		name, theirs, problem, checkAt = profile.Name, profile.ID, "", new(date.Now(ctx).Add(checkEvery))
	}

	if account.ID == 0 {
		account.Name, account.Account, account.CheckAt = name, theirs, checkAt
		account.Settings, account.Secrets = crypt.NewEncrypted(settings), crypt.NewEncrypted(secrets)

		return account, model.Create(ctx, &account)
	}

	return account, model.Update(ctx, &account, db.Values{
		"name": name, "account": theirs, "problem": problem, "check_at": checkAt,
		"settings": crypt.NewEncrypted(settings), "secrets": crypt.NewEncrypted(secrets),
	})
}

// free makes sure that no other entry of the store is for the same account.
func free(ctx context.Context, account models.SocialAccount, profile network.Profile) error {
	taken, err := model.Query[models.SocialAccount]().
		WhereEq("store_id", account.StoreID).WhereEq("network", account.Network).WhereEq("account", profile.ID).WhereNe("id", account.ID).Exists(ctx)
	if err == nil && taken {
		return &Problem{"settings", profile.Name + " is connected already."}
	}

	return err
}

// SignsIn tells whether the owner of an account has to sign in to its network.
func SignsIn(ctx context.Context, account models.SocialAccount) bool {
	client, err := open(ctx, account)
	if err != nil {
		return false
	}

	_, ok := client.(network.Authorizer)

	return ok
}

// Choice is a network that an account can be connected on.
type Choice struct {
	module.Info
	SignsIn bool `json:"signs_in"`
}

func Choices(ctx context.Context) []Choice {
	choices := []Choice{}
	for _, info := range module.From(ctx).Networks() {
		choices = append(choices, Choice{info, SignsIn(ctx, models.SocialAccount{Network: info.ID})})
	}

	return choices
}

func open(ctx context.Context, account models.SocialAccount) (network.Client, error) {
	_, found, ok := module.From(ctx).Network(account.Network)
	if !ok {
		return nil, fmt.Errorf("the module %q isn't installed", account.Network)
	}

	return found.Open(&network.Account{
		Settings: account.Settings.Value, Secrets: maps.Clone(account.Secrets.Value),
		Store: func(ctx context.Context, secrets map[string]string) error {
			_, err := model.Query[models.SocialAccount]().WhereEq("id", account.ID).Update(ctx, db.Values{"secrets": crypt.NewEncrypted(secrets)})

			return err
		},
	}), nil
}

// ReturnAddress is where networks send the owner back to after signing in. It is
// the same for every store, like the admin.
func ReturnAddress(ctx context.Context) string {
	return store.First(ctx).URL + "/admin/marketing/social/authorized"
}

// StartSignIn returns the address where the owner lets Slate into an account.
func StartSignIn(ctx context.Context, account models.SocialAccount) (string, error) {
	client, err := open(ctx, account)
	if err != nil {
		return "", err
	}

	authorizer, ok := client.(network.Authorizer)
	if !ok {
		return "", &Problem{"settings", account.Name + " needs no sign-in."}
	}

	state := rand.Text()
	secrets := maps.Clone(account.Secrets.Value)
	secrets[signInState] = state

	if err := model.Update(ctx, &account, db.Values{"secrets": crypt.NewEncrypted(secrets)}); err != nil {
		return "", err
	}

	return authorizer.AuthorizeURL(ReturnAddress(ctx), strconv.FormatInt(account.ID, 10)+"."+state), nil
}

// FinishSignIn handles the owner's return from the network. One sign-in can
// give several accounts, such as all pages that someone manages. Each becomes
// an account of its own.
func FinishSignIn(ctx context.Context, query url.Values) (models.SocialAccount, error) {
	id, state, _ := strings.Cut(query.Get("state"), ".")
	accountID, _ := strconv.ParseInt(id, 10, 64)

	account, err := model.Find[models.SocialAccount](ctx, accountID)
	if err != nil {
		return account, err
	}

	expected := account.Secrets.Value[signInState]
	if expected == "" || subtle.ConstantTimeCompare([]byte(expected), []byte(state)) != 1 {
		return account, &Problem{"settings", "This sign-in was started somewhere else or has been used. Try again."}
	}

	if query.Get("code") == "" {
		return account, &Problem{"settings", "The network didn't let Slate in."}
	}

	client, err := open(ctx, account)
	if err != nil {
		return account, err
	}

	authorizer, ok := client.(network.Authorizer)
	if !ok {
		return account, &Problem{"settings", account.Name + " needs no sign-in."}
	}

	grants, err := authorizer.Authorize(ctx, query.Get("code"), ReturnAddress(ctx))
	if err != nil {
		return account, &Problem{"settings", "The sign-in didn't work: " + explain(err)}
	}
	if len(grants) == 0 {
		return account, &Problem{"settings", "The network gave Slate no account to post on. Sign in again and choose one there."}
	}

	return account, db.Transaction(ctx, func(ctx context.Context) error { return accept(ctx, &account, grants) })
}

func accept(ctx context.Context, account *models.SocialAccount, grants []network.Grant) error {
	known, err := model.Query[models.SocialAccount]().WhereEq("store_id", account.StoreID).WhereEq("network", account.Network).WhereNe("account", "").LockForUpdate().Get(ctx)
	if err != nil {
		return err
	}

	if account.Account != "" && !slices.ContainsFunc(grants, func(g network.Grant) bool { return g.Profile.ID == account.Account }) {
		return &Problem{"settings", "You signed in to another account. Sign in to " + account.Name + ", or add the other one as a new account."}
	}

	for _, grant := range grants {
		values := db.Values{
			"name": grant.Profile.Name, "account": grant.Profile.ID, "secrets": crypt.NewEncrypted(grant.Secrets),
			"settings": account.Settings, "problem": "", "check_at": date.Now(ctx).Add(checkEvery),
		}

		at := slices.IndexFunc(known, func(a models.SocialAccount) bool { return a.Account == grant.Profile.ID })

		switch {
		case at >= 0:
			err = model.Update(ctx, &known[at], values)
		case account.Account == "":
			err = model.Update(ctx, account, values)
		default:
			err = model.Create(ctx, &models.SocialAccount{
				StoreID: account.StoreID, Network: account.Network, Name: grant.Profile.Name, Account: grant.Profile.ID,
				Settings: account.Settings, Secrets: crypt.NewEncrypted(grant.Secrets), CheckAt: new(date.Now(ctx).Add(checkEvery)),
			})
		}
		if err != nil {
			return err
		}
	}

	// Everything was connected before, so the new entry is one too many...
	if account.Account == "" {
		return model.Delete(ctx, account)
	}

	return nil
}

// Remove forgets an account. What was posted on it stays there.
func Remove(ctx context.Context, account models.SocialAccount) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		waiting, err := model.Query[models.SocialDelivery]().WhereEq("social_account_id", account.ID).WhereEq("status", models.DeliveryWaiting).Exists(ctx)
		if err != nil {
			return err
		}
		if waiting {
			return &Problem{"account", "Posts are scheduled for this account. Change or delete those first."}
		}

		// Drafts would otherwise have a place to go that no longer exists...
		_, err = model.Query[models.SocialDelivery]().WhereEq("social_account_id", account.ID).WhereEq("status", models.DeliveryDraft).Delete(ctx)
		if err != nil {
			return err
		}

		return model.Delete(ctx, &account)
	})
}

// checkAccounts looks after accounts that weren't checked for a week.
func checkAccounts(ctx context.Context) error {
	for {
		account, found, err := claimAccount(ctx)
		if err != nil || !found {
			return err
		}

		if err := checkAccount(ctx, account); err != nil {
			return err
		}
	}
}

func claimAccount(ctx context.Context) (account models.SocialAccount, found bool, err error) {
	err = db.Transaction(ctx, func(ctx context.Context) error {
		now := date.Now(ctx)

		account, err = model.Query[models.SocialAccount]().WhereNe("account", "").WhereLe("check_at", now).
			OrderBy("check_at").LockForUpdate().SkipLocked().First(ctx)
		if db.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}

		found = true

		return model.Update(ctx, &account, db.Values{"check_at": now.Add(checkLease)})
	})

	return account, found, err
}

func checkAccount(ctx context.Context, account models.SocialAccount) error {
	client, err := open(ctx, account)
	if err != nil {
		return change(ctx, account.ID, db.Values{"problem": err.Error(), "check_at": date.Now(ctx).Add(checkEvery)})
	}

	profile, err := client.Check(ctx)

	switch refused, _ := errors.AsType[*network.Refused](err); {
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.Is(err, network.ErrSignIn):
		return change(ctx, account.ID, db.Values{"problem": signInAgain, "check_at": date.Now(ctx).Add(checkEvery)})
	case refused != nil:
		return change(ctx, account.ID, db.Values{"problem": refused.Message, "check_at": date.Now(ctx).Add(checkEvery)})
	case err != nil:
		return change(ctx, account.ID, db.Values{"check_at": date.Now(ctx).Add(checkAgain)})
	}

	return change(ctx, account.ID, db.Values{"name": profile.Name, "problem": "", "check_at": date.Now(ctx).Add(checkEvery)})
}

const signInAgain = "Slate can't post here anymore. Connect the account again."

func change(ctx context.Context, accountID int64, values db.Values) error {
	_, err := model.Query[models.SocialAccount]().WhereEq("id", accountID).Update(ctx, values)

	return err
}
