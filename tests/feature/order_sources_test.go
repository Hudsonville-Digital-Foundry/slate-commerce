package feature_test

import (
	"slices"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

// offersSources checks where the list of orders lets someone look.
func offersSources(t testing.TB, client *laraveltest.Client, user models.User, want ...string) {
	t.Helper()

	sources := client.ActingAs(&user).Get("/admin/orders").AssertOK().Prop[[]obj]("sources")

	names := []string{}
	for _, s := range sources {
		names = append(names, s["name"].(string))
	}

	slices.Sort(names)
	slices.Sort(want)

	if !slices.Equal(names, want) {
		t.Fatalf("orders can be from %q, want %q", names, want)
	}
}

func TestOrdersAreFilteredByWhatIsSetUp(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	newSquare(client)
	second, _ := secondStore(t, client)
	owner := limitedTo(client, models.RoleOwner)
	must(t, model.Update(ctx, &owner, map[string]any{"store_ids": nil}))
	there := limitedTo(client, models.RoleManager, second.ID)
	offersSources(t, client, owner, "Online store")

	for _, connector := range []string{"slate", "ebay"} {
		must(t, model.Create(ctx, &models.SyncConnection{Connector: connector, Name: connector, StoreID: models.FirstStore}))
	}
	enable(t, ctx, "square", module.Settings{"access_token": "token"})
	offersSources(t, client, owner, "Online store", "eBay", "Square")
	offersSources(t, client, there, "Online store", "Square")

	// Orders stay when the connection that brought them is gone...
	for _, source := range []string{"shopify", models.SourceImport} {
		must(t, model.Create(ctx, &models.Order{
			Number: source, Token: source, Source: source, StoreID: second.ID, Currency: "USD", Status: models.OrderOpen,
			PaymentStatus: models.PaymentPaid, FulfillmentStatus: models.Unfulfilled, PlacedAt: time.Now(),
		}))
	}
	offersSources(t, client, there, "Online store", "Square", "Shopify", "Imported")
	offersSources(t, client, owner, "Online store", "eBay", "Square", "Shopify", "Imported")
}
