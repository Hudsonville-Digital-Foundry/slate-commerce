package feature_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/events"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/importer"
	"github.com/hudsonville-digital-foundry/slate-commerce/mails"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

const detroit = "America/Detroit"

// eventForm is what the admin sends for an event in two days, with changes.
func eventForm(t testing.TB, ctx context.Context, title string, details obj) obj {
	t.Helper()
	enable(t, ctx, "events", nil)

	event := obj{
		"place": "Back room", "address": "1 Main St", "time_zone": detroit, "admission": "open", "per_booking": 4,
		"starts_at": date.Now(ctx).Add(48 * time.Hour), "ends_at": date.Now(ctx).Add(52 * time.Hour),
	}
	for key, value := range details {
		event[key] = value
	}

	return obj{"kind": "event", "title": title, "body": "<p>Bring a deck</p>", "publish": true, "event": event}
}

func addEvent(t testing.TB, client *laraveltest.Client, title string, details obj) models.Event {
	t.Helper()
	signIn(client, models.RoleManager).WithoutRedirects().
		PostJSON("/admin/website/articles", eventForm(t, client.Context(), title, details)).AssertFound()

	event, err := model.Query[models.Event]().With("dates").OrderByDesc("id").First(client.Context())
	must(t, err)

	return event
}

func bookings(t testing.TB, ctx context.Context) []models.Booking {
	t.Helper()
	found, err := model.Query[models.Booking]().With("tickets").OrderBy("id").Get(ctx)
	must(t, err)

	return found
}

func TestAnOpenEventNeedsNoSignUp(t *testing.T) {
	client := tests.New(t)
	told := listen(t, client)
	event := addEvent(t, client, "Holiday hangout", nil)
	manager := signIn(client, models.RoleManager)

	client.Get("/api/storefront/events").AssertOK().AssertJSONPath("meta.total", 1).AssertJSONPath("data.0.admission", "open").
		AssertJSONPath("data.0.place", "Back room").AssertJSONPath("data.0.dates.0.tickets_url", nil).AssertJSONPath("data.0.repeats", nil)
	client.Get("/api/storefront/posts").AssertJSONPath("meta.total", 0)
	client.Get("/book/" + text(event.Dates[0].ID)).AssertNotFound()
	signIn(client, models.RoleFulfillment).Get("/admin/events").AssertOK().AssertProp("dates.data.0.title", "Holiday hangout")

	path := "/admin/website/articles/" + text(event.ArticleID)
	manager.Get(path).AssertProp("article.event.place", "Back room")
	manager.PostJSON("/admin/website/articles", eventForm(t, client.Context(), "Nowhen", obj{"starts_at": nil})).AssertInvalid("starts_at")
	manager.PostJSON("/admin/website/articles", eventForm(t, client.Context(), "Backwards", obj{"ends_at": date.Now(client.Context())})).AssertInvalid("ends_at")
	client.AssertDatabaseCount("articles", 1)

	// The place changes for visitors right away, and their site hears about it...
	manager.WithoutRedirects().PutJSON(path, eventForm(t, client.Context(), "Holiday hangout", obj{"place": "Front room", "starts_at": event.StartsAt, "ends_at": event.EndsAt}))
	client.Get("/api/storefront/events/holiday-hangout").AssertJSONPath("place", "Front room")
	if got := told(); !strings.HasPrefix(got, "published published") {
		t.Errorf("webhooks got %q", got)
	}

	// It leaves the list when it is over, and links to it keep working...
	client.Travel(53 * time.Hour)
	client.Get("/api/storefront/events").AssertJSONPath("meta.total", 0)
	client.Get("/api/storefront/events/holiday-hangout").AssertOK().AssertJSONCount("dates", 1)
	manager.Get("/admin/events?past=true").AssertPropCount("dates.data", 1)
	manager.WithoutRedirects().DeleteJSON(path, nil).AssertFound()
	client.AssertDatabaseCount("event_dates", 0)
}

func TestARepeatingEventKeepsItsHourAndItsWeekday(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	zone, err := time.LoadLocation(detroit)
	must(t, err)

	// The clocks change on March 14...
	client.TravelTo(time.Date(2027, 2, 1, 12, 0, 0, 0, time.UTC))
	starts := time.Date(2027, 2, 19, 18, 0, 0, 0, zone)
	event := addEvent(t, client, "Friday night", obj{"starts_at": starts, "ends_at": starts.Add(4 * time.Hour), "repeats": "monthly"})

	days := func() string {
		t.Helper()
		dates, err := model.Query[models.EventDate]().WhereEq("event_id", event.ID).OrderBy("starts_at").Get(ctx)
		must(t, err)

		list := []string{}
		for _, d := range dates {
			list = append(list, d.StartsAt.In(zone).Format("1/2 15"))
		}

		return strings.Join(list, ", ")
	}

	if got := days(); got != "2/19 18, 3/19 18, 4/16 18" {
		t.Fatalf("monthly dates are %s", got)
	}

	client.TravelTo(time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC))
	must(t, events.Work(ctx))
	must(t, events.Work(ctx))
	if got := days(); got != "2/19 18, 3/19 18, 4/16 18, 5/21 18" {
		t.Fatalf("later the dates are %s", got)
	}

	// One date moves on its own, another is called off, and both stay that way...
	manager := signIn(client, models.RoleManager).WithoutRedirects()
	dates, err := model.Query[models.EventDate]().WhereEq("event_id", event.ID).OrderBy("starts_at").Get(ctx)
	must(t, err)
	manager.PutJSON("/admin/events/dates/"+text(dates[1].ID), obj{"starts_at": dates[1].StartsAt.Add(time.Hour)}).AssertFound()
	manager.PostJSON("/admin/events/dates/"+text(dates[2].ID)+"/cancellation", nil).AssertFound()
	must(t, events.Work(ctx))
	if got := days(); got != "2/19 18, 3/19 19, 4/16 18, 5/21 18" {
		t.Fatalf("after moving one the dates are %s", got)
	}
	client.Get("/api/storefront/events/friday-night").AssertJSONPath("dates.1.canceled", true).AssertJSONPath("repeats", "monthly")

	// Changing how it repeats replaces what is ahead, and keeps what was...
	form := eventForm(t, ctx, "Friday night", obj{"starts_at": starts, "ends_at": starts.Add(4 * time.Hour), "repeats": "fortnightly", "repeats_until": time.Date(2027, 4, 5, 0, 0, 0, 0, zone)})
	manager.PutJSON("/admin/website/articles/"+text(event.ArticleID), form).AssertFound()
	if got := days(); got != "2/19 18, 3/5 18, 3/19 19, 4/2 18" {
		t.Fatalf("every two weeks the dates are %s", got)
	}
}

func TestFreeTicketsRunOut(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sent := mailtest.New(client)
	event := addEvent(t, client, "Learn to play", obj{"admission": "tickets", "seats": 5})
	page := "/book/" + text(event.Dates[0].ID)

	client.Get("/api/storefront/events/learn-to-play").AssertJSONPath("dates.0.seats_left", 5).
		AssertJSONPath("dates.0.tickets_url", "http://localhost:8000"+page)
	client.Get(page).AssertOK().AssertInertia("Tickets/Create").AssertProp("seats_left", 5)
	client.PostJSON(page, obj{"name": "Sam", "email": "sam@example.com", "quantity": 5}).AssertInvalid("quantity")
	client.PostJSON(page, obj{"name": "Sam", "email": "nonsense", "quantity": 1}).AssertInvalid("email")
	client.PostJSON(page, obj{"name": "Sam", "quantity": 1}).AssertInvalid("email")

	book := func(name string, quantity int) *webtest.Response {
		return client.WithHeader("X-Inertia", "true").PostJSON(page, obj{"name": name, "email": name + "@example.com", "quantity": quantity})
	}
	book("sam", 4)
	book("kim", 2).AssertInvalid("quantity")
	client.AssertDatabaseCount("bookings", 1)

	sams := bookings(t, ctx)[0]
	mine := "/tickets/" + sams.Token
	client.Get(mine).AssertOK().AssertInertia("Tickets/Show").AssertPropCount("tickets", 4).AssertProp("free", true)
	if png := client.Get(mine + "/codes/" + text(sams.Tickets[0].ID)).AssertOK(); png.Header.Get("Content-Type") != "image/png" || !strings.HasPrefix(png.Body, "\x89PNG") {
		t.Error("the code isn't a picture")
	}
	client.Get(mine + "/codes/999").AssertNotFound()
	client.Get(mine + "/passes/" + text(sams.Tickets[0].ID) + "/apple").AssertNotFound()

	// Giving them back makes room...
	client.WithoutRedirects().PostJSON(mine+"/cancellation", nil).AssertFound()
	client.Get(mine).AssertProp("status", "canceled").AssertPropCount("tickets", 0)
	book("kim", 2)
	client.Get("/api/storefront/events/learn-to-play").AssertJSONPath("dates.0.seats_left", 3)

	// Staff put someone on the list, move the date, and call it off...
	manager := signIn(client, models.RoleManager).WithoutRedirects()
	path := "/admin/events/dates/" + text(event.Dates[0].ID)
	signIn(client, models.RoleFulfillment).WithoutRedirects().PostJSON(path+"/bookings", obj{"name": "Walk-in", "quantity": 3}).AssertFound()
	manager.PostJSON(path+"/bookings", obj{"name": "One more", "quantity": 1}).AssertInvalid("quantity")
	manager.Get(path).AssertOK().AssertPropCount("bookings", 3).AssertProp("date.taken", 5).AssertProp("date.left", 0)
	deliverEvents(t, client)
	manager.PutJSON(path, obj{"starts_at": event.StartsAt.Add(time.Hour), "seats": 9}).AssertFound()
	deliverEvents(t, client)
	manager.PostJSON(path+"/cancellation", nil).AssertFound()
	deliverEvents(t, client)

	for _, title := range []string{"You're in: Learn to play", "New details for Learn to play", "Learn to play is canceled"} {
		sent.AssertSent(func(m mails.Tickets, _ *mail.Email) bool { return m.Title == title && strings.Contains(m.When, "at") })
	}
	// The walk-in left no address, and Sam gave the tickets back before the first email went out...
	sent.AssertSentTimes[mails.Tickets](3)

	client.PostJSON(page, obj{"name": "Late", "email": "late@example.com", "quantity": 1}).AssertInvalid("quantity")
	manager.DeleteJSON("/admin/website/articles/"+text(event.ArticleID), nil).AssertInvalid("event")
	signIn(client, models.RoleFulfillment).PostJSON(path+"/cancellation", nil).AssertForbidden()
}

func TestPaidTicketsFollowTheirOrder(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sent := mailtest.New(client)
	taxedLocation(t, ctx)
	enable(t, ctx, "test_payments", nil)
	event := addEvent(t, client, "Tournament", obj{"admission": "tickets", "seats": 2, "price": 1000, "taxable": true})
	page := "/book/" + text(event.Dates[0].ID)

	buy := func(email string, quantity, price int) *webtest.Response {
		return client.WithoutRedirects().WithHeader("X-Inertia", "true").
			PostJSON(page, obj{"name": "Sam Vale", "email": email, "quantity": quantity, "provider": "test_payments", "price": price})
	}
	buy("sam@example.com", 2, 500).AssertInvalid("price")
	next := strings.TrimPrefix(buy("sam@example.com", 2, 1000).Header.Get("X-Inertia-Location"), "http://localhost:8000")

	// The seats are taken while Sam pays, but the tickets don't work yet...
	sams := bookings(t, ctx)[0]
	mine := "/tickets/" + sams.Token
	client.Get(mine).AssertProp("status", "pending").AssertPropCount("tickets", 0)
	buy("kim@example.com", 1, 1000).AssertInvalid("quantity")
	client.AssertDatabaseCount("orders", 1)

	pay(client, next, "yes")
	order := onlyOrder(t, ctx)
	client.Get("/checkout/orders/"+order.Token).AssertProp("order.payment_status", "paid").AssertProp("tickets_url", "http://localhost:8000"+mine)
	client.Get(mine).AssertProp("status", "confirmed").AssertPropCount("tickets", 2).AssertProp("free", false)
	if order.Total != 2140 || order.TaxTotal != 140 || *order.CustomerID != *sams.CustomerID && sams.CustomerID != nil {
		t.Errorf("the order is %+v", order)
	}
	client.PostJSON(mine+"/cancellation", nil).AssertNotFound()
	deliverEvents(t, client)
	deliverEvents(t, client)
	sent.AssertSentTimes[mails.Tickets](1)

	// A refund of everything takes the tickets back...
	manager := signIn(client, models.RoleManager).WithoutRedirects()
	manager.PostJSON("/admin/orders/"+text(order.ID)+"/refunds", obj{"amount": 2140}).AssertFound()
	deliverEvents(t, client)
	client.Get(mine).AssertProp("status", "canceled")

	// ...and so does not paying in time.
	buy("kim@example.com", 2, 1000)
	client.Travel(24 * time.Hour)
	must(t, client.Tick("expire-orders"))
	deliverEvents(t, client)
	client.Get("/api/storefront/events/tournament").AssertJSONPath("dates.0.seats_left", 2)
}

func TestTypingTheAddressOfACompanyStillCostsTax(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	taxedLocation(t, ctx)
	enable(t, ctx, "test_payments", nil)
	company(t, ctx, models.Company{Name: "Arcade", TaxExempt: true, TaxCertificate: "IN-1"}, "arcade@example.com")
	event := addEvent(t, client, "Tournament", obj{"admission": "tickets", "price": 1000, "taxable": true})

	client.WithoutRedirects().WithHeader("X-Inertia", "true").PostJSON("/book/"+text(event.Dates[0].ID),
		obj{"name": "Sam Vale", "email": "arcade@example.com", "quantity": 1, "provider": "test_payments", "price": 1000})
	if order := onlyOrder(t, ctx); order.TaxTotal != 70 || order.TaxExempt || order.CompanyID != nil {
		t.Errorf("the order is %+v", order)
	}
}

func TestPhonesCheckPeopleIn(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	event := addEvent(t, client, "Tournament", obj{"admission": "tickets"})
	other := addEvent(t, client, "Another night", obj{"admission": "tickets"})
	staff := signIn(client, models.RoleFulfillment)

	staff.WithoutRedirects().PostJSON("/admin/events/dates/"+text(event.Dates[0].ID)+"/bookings", obj{"name": "Sam", "email": "sam@example.com", "quantity": 2}).AssertFound()
	staff.WithoutRedirects().PostJSON("/admin/events/dates/"+text(other.Dates[0].ID)+"/bookings", obj{"name": "Kim", "quantity": 1}).AssertFound()
	booked := bookings(t, ctx)
	first, second, elsewhere := booked[0].Tickets[0], booked[0].Tickets[1], booked[1].Tickets[0]

	path := "/admin/check-in/" + text(event.Dates[0].ID)
	page := staff.Get(path).AssertOK().AssertInertia("CheckIn").AssertPropCount("guests", 2).AssertProp("guests.1.number", 2).AssertProp("guests.1.of", 2)
	if strings.Contains(page.Body, "sam@example.com") {
		t.Error("the phone keeps an email address")
	}
	staff.Get("/admin/check-in/worker.js").AssertOK().AssertSee("respondWith")
	client.PostJSON(path+"/scans", obj{}).AssertUnauthorized()

	// A phone was offline for an hour, and sends everything twice because the first answer got lost...
	client.Travel(49 * time.Hour)
	at := date.Now(ctx).Add(-time.Hour)
	scans := obj{"scans": []obj{{"key": "a", "code": first.Code, "at": at}, {"key": "b", "code": elsewhere.Code, "at": at}, {"key": "c", "code": "nonsense", "at": at}}}
	for range 2 {
		staff.PostJSON(path+"/scans", scans).AssertOK().AssertJSONPath("results.0.result", "in").AssertJSONPath("results.1.result", "refused").
			AssertJSONPath("results.2.result", "refused").AssertJSONPath("guests.0.check_in_key", "a")
	}
	found, err := model.Find[models.Ticket](ctx, first.ID)
	must(t, err)
	if !found.CheckedInAt.Equal(at.Truncate(time.Microsecond)) {
		t.Errorf("came in at %s, not %s", found.CheckedInAt, at)
	}

	// Another phone scanned the same ticket...
	staff.PostJSON(path+"/scans", obj{"scans": []obj{{"key": "z", "code": first.Code, "at": at}}}).AssertJSONPath("results.0.result", "again")
	staff.PostJSON(path+"/scans", obj{"scans": []obj{{"key": "z", "code": first.Code, "out": true}}}).AssertJSONPath("guests.0.check_in_key", "a")
	staff.PostJSON(path+"/scans", obj{"scans": []obj{{"key": "a", "code": first.Code, "out": true}}}).AssertJSONPath("guests.0.checked_in_at", nil)

	// A canceled ticket lets nobody in...
	signIn(client, models.RoleManager).WithoutRedirects().DeleteJSON("/admin/events/bookings/"+text(booked[0].ID)+"/tickets/"+text(second.ID), nil).AssertFound()
	staff.PostJSON(path+"/scans", obj{"scans": []obj{{"key": "d", "code": second.Code, "at": at}}}).AssertJSONPath("results.0.result", "refused").AssertJSONCount("guests", 1)
}

func TestPostsWithADateAreImportedAsEvents(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	starts := date.Now(ctx).AddDate(0, 0, 3).UTC().Truncate(time.Second)
	csv := "Handle,Title,Body HTML,Published,Blog: Handle,Metafield: event.date [date_time],Metafield: event.location [single_line_text_field]\n" +
		"game-night,Game night,<p>Come play.</p>,TRUE,events," + starts.Format(time.RFC3339) + ",The back room\n" +
		"hello,Hello,<p>Hi.</p>,TRUE,news,,\n"

	if result := importCSV(t, ctx, importer.Posts, csv); result.Created != 2 || result.Skipped != 0 {
		t.Fatalf("the import is %+v", result)
	}
	client.Get("/api/storefront/posts").AssertJSONPath("meta.total", 1).AssertJSONPath("data.0.handle", "hello")
	client.Get("/api/storefront/events").AssertJSONPath("meta.total", 1).AssertJSONPath("data.0.handle", "game-night").
		AssertJSONPath("data.0.place", "The back room").AssertJSONPath("data.0.admission", "open").AssertJSONCount("data.0.dates", 1)

	if again := importCSV(t, ctx, importer.Posts, csv); again.Updated != 2 {
		t.Errorf("importing again: %+v", again)
	}
	client.Get("/api/storefront/events").AssertJSONCount("data.0.dates", 1)
}
