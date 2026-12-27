package feature_test

import (
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

func TestCustomersWithoutANameHaveANumber(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	manager := signIn(client, models.RoleManager)

	email := "ada@example.com"
	unnamed, till := models.Customer{Phone: "(260) 555-0123"}, models.Customer{FirstName: "Customer", Phone: "260-555-0199"}
	known, mailed := models.Customer{FirstName: "Grace", LastName: "Hopper"}, models.Customer{Email: &email}
	for _, c := range []*models.Customer{&unnamed, &till, &known, &mailed} {
		must(t, model.Create(ctx, c))
	}

	for want, c := range map[string]models.Customer{
		"Customer #" + text(unnamed.ID): unnamed, "Customer #" + text(till.ID): till, "Grace Hopper": known, "ada@example.com": mailed,
	} {
		if got := c.Label(); got != want {
			t.Errorf("the label is %q, not %q", got, want)
		}
	}

	for _, search := range []string{text(till.ID), "%23" + text(till.ID), "customer+%23" + text(till.ID), "5550199"} {
		manager.Get("/admin/customers?search="+search).AssertOK().AssertProp("customers.data.0.id", till.ID)
		manager.GetJSON("/admin/lookups/customers?search="+search).AssertJSONPath("data.0.id", till.ID)
	}
	manager.Get("/admin/customers?search=99999999999999999999").AssertOK().AssertProp("customers.total", 0)
	manager.Get("/admin/customers?search=grace").AssertOK().AssertProp("customers.total", 1)

	// A sale to nobody in particular has no customer to name...
	for number, customer := range map[string]*int64{"1": &unnamed.ID, "2": &till.ID, "3": nil} {
		must(t, model.Create(ctx, &models.Order{
			Number: number, Token: number, Source: "lightspeed", Origin: "Till", Currency: "USD", Total: 500, Subtotal: 500, CustomerID: customer,
			Status: models.OrderCompleted, PaymentStatus: models.PaymentPaid, FulfillmentStatus: models.Fulfilled, PlacedAt: date.Now(ctx),
		}))
	}

	question := obj{"source": "orders", "columns": []string{"number", "customer"}, "period": obj{"id": "all"}, "sort": obj{"column": 0}}
	manager.PostJSON("/admin/reports/previews", draft("", "table", question)).AssertOK().
		AssertJSONPath("rows", []any{[]any{"1", unnamed.Label()}, []any{"2", till.Label()}, []any{"3", nil}})
}
