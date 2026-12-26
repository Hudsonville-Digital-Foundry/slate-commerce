package wholesale

import (
	"context"
	"errors"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/wholesale"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// ErrClosed means that the store takes no applications.
var ErrClosed = errors.New("this store takes no applications for business accounts")

// LoadSettings reads the settings of the store that ctx is about.
func LoadSettings(ctx context.Context) (models.WholesaleSettings, error) {
	storeID := store.From(ctx).ID

	settings, err := model.Query[models.WholesaleSettings]().WhereEq("store_id", storeID).First(ctx)
	if db.IsNotFound(err) {
		return models.WholesaleSettings{
			StoreID: storeID, Introduction: "Do you want to sell our products? Tell us about your business. We'll email you when your account is ready.",
		}, nil
	}

	return settings, err
}

// ApplicationEvent is what the emails about an application need to know.
type ApplicationEvent struct {
	ApplicationID int64 `json:"application_id"`
}

// Applications returns a store's settings, and whether businesses can apply now.
func Applications(ctx context.Context) (models.WholesaleSettings, bool, error) {
	settings, err := LoadSettings(ctx)
	if err != nil || !settings.TakesApplications {
		return settings, false, err
	}

	on, err := module.Enabled(ctx, wholesale.ID)

	return settings, on, err
}

// Apply saves an application for staff to decide on.
func Apply(ctx context.Context, application models.CompanyApplication) error {
	_, open, err := Applications(ctx)
	if err != nil {
		return err
	}

	if !open {
		return ErrClosed
	}

	application.StoreID = store.From(ctx).ID
	application.Status, application.Email = models.ApplicationPending, checkout.NormalizeEmail(application.Email)
	application.Address.V.Company = application.Name

	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Create(ctx, &application); err != nil {
			return err
		}

		return outbox.Publish(ctx, outbox.ApplicationReceived, ApplicationEvent{application.ID})
	})
}

// Approve opens an account for a business that applied. Whoever applied can buy
// for it right away, and gets an email with the reply in it.
func Approve(ctx context.Context, applicationID, userID int64, company models.Company, reply string) (models.Company, error) {
	err := decide(ctx, applicationID, func(ctx context.Context, application *models.CompanyApplication) error {
		if err := model.Create(ctx, &company); err != nil {
			return err
		}

		if err := addPerson(ctx, company, application.Email, application.Address.V); err != nil {
			return err
		}

		err := model.Update(ctx, application, db.Values{
			"status": models.ApplicationApproved, "company_id": company.ID, "user_id": userID, "reply": reply, "decided_at": date.Now(ctx),
		})
		if err != nil {
			return err
		}

		return outbox.Publish(ctx, outbox.ApplicationDecided, ApplicationEvent{application.ID})
	})

	return company, err
}

// Decline turns an application down. It can still be approved later.
func Decline(ctx context.Context, applicationID, userID int64, reply string, tell bool) error {
	return decide(ctx, applicationID, func(ctx context.Context, application *models.CompanyApplication) error {
		if application.Status == models.ApplicationDeclined {
			return &Problem{"application", "This application was declined already."}
		}

		err := model.Update(ctx, application, db.Values{
			"status": models.ApplicationDeclined, "user_id": userID, "reply": reply, "decided_at": date.Now(ctx),
		})
		if err != nil || !tell {
			return err
		}

		return outbox.Publish(ctx, outbox.ApplicationDecided, ApplicationEvent{application.ID})
	})
}

func decide(ctx context.Context, id int64, decision func(context.Context, *models.CompanyApplication) error) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		application, err := model.Query[models.CompanyApplication]().LockForUpdate().Find(ctx, id)
		if err != nil {
			return err
		}

		if application.Status == models.ApplicationApproved {
			return &Problem{"application", "This application was approved already."}
		}

		return decision(ctx, &application)
	})
}
