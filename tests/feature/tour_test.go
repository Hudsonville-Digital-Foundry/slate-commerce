package feature_test

import (
	"slices"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/database/factories"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
	"github.com/hudsonville-digital-foundry/slate-commerce/tour"
)

const tourPath = "/admin/tour"

// arrive signs someone in with their password, so that the session is real.
func arrive(t *testing.T, client *laraveltest.Client, user models.User) *laraveltest.Client {
	t.Helper()
	who := client.WithoutRedirects()
	who.PostJSON("/login", obj{"email": user.Email, "password": "password"}).AssertRedirect("/admin")

	return who
}

func tourOf(who *laraveltest.Client) tour.State {
	return who.Get("/admin").AssertOK().Prop[tour.State]("tour")
}

func TestSomeoneNewIsWelcomedUntilTheyAnswer(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User, func(u *models.User) { u.Role = models.RoleFulfillment })
	who := arrive(t, client, user)

	if got := tourOf(who); !got.Welcome || got.Later {
		t.Fatalf("got %+v, want a welcome", got)
	}

	who.PutJSON(tourPath, obj{"action": "skip"}).AssertOK()
	if got := tourOf(who); !got.Welcome || !got.Later {
		t.Fatalf("got %+v, want the welcome to wait", got)
	}

	who.Post("/admin/logout", nil)
	who = arrive(t, client, user)
	if got := tourOf(who); !got.Welcome || got.Later {
		t.Fatalf("got %+v, want the welcome back after they sign in again", got)
	}

	who.PutJSON(tourPath, obj{"action": "dismiss"}).AssertOK()
	if got := tourOf(who); got.Welcome {
		t.Fatalf("got %+v, want no welcome anymore", got)
	}
}

func TestStaffGoOnWithTheirTour(t *testing.T) {
	client := tests.New(t)
	who := arrive(t, client, client.Create(factories.User))
	colleague := client.Create(factories.User)

	who.PutJSON(tourPath, obj{"action": "start", "lesson": "send-order"}).AssertOK()
	if got := tourOf(who); got.Welcome || got.Current != "send-order" || len(got.Done) != 0 {
		t.Fatalf("got %+v, want them in the lesson", got)
	}

	for range 2 {
		who.PutJSON(tourPath, obj{"action": "finish", "lesson": "send-order"}).AssertOK()
	}
	if got := tourOf(who); got.Current != "" || !slices.Equal(got.Done, []string{"send-order"}) {
		t.Fatalf("got %+v, want the lesson done once", got)
	}

	for _, wrong := range []obj{{"action": "start"}, {"action": "finish", "lesson": "Not a lesson"}, {"action": "dance"}, {}} {
		who.PutJSON(tourPath, wrong).AssertUnprocessable()
	}

	found, err := model.Find[models.User](client.Context(), colleague.ID)
	must(t, err)
	if found.Tour != nil {
		t.Fatalf("got %+v, want nobody else's tour to change", found.Tour)
	}
}

func TestThePracticeStoreCantChangeTheRealOne(t *testing.T) {
	client := tests.New(t)
	owner := signIn(client, models.RoleOwner)
	variant := sell(t, client.Context(), "Mug", 1800, 5)
	count := obj{"variant_id": variant.ID, "location_id": mainLocation(t, client.Context()), "on_hand": 2}

	practicing := owner.WithHeader("Referer", "http://localhost:8000/admin/practice/inventory")
	practicing.PutJSON("/admin/inventory", count).AssertForbidden()
	practicing.PutJSON(tourPath, obj{"action": "finish", "lesson": "count-stock"}).AssertOK()
	if onHand, _ := level(t, client.Context(), variant.ID); onHand != 5 {
		t.Fatalf("got %d on hand, want practice to leave the 5", onHand)
	}

	owner.WithHeader("Referer", "http://localhost:8000/admin/inventory").PutJSON("/admin/inventory", count)
	if onHand, _ := level(t, client.Context(), variant.ID); onHand != 2 {
		t.Fatalf("got %d on hand, want the real count", onHand)
	}
}

func TestEveryPageOfThePracticeStoreStartsWithTheLessons(t *testing.T) {
	client := tests.New(t)
	packer := signIn(client, models.RoleFulfillment)

	for _, path := range []string{"/admin/practice", "/admin/practice/orders", "/admin/practice/orders/9000000001"} {
		packer.Get(path).AssertOK().AssertInertia("Admin/Practice")
	}
}
