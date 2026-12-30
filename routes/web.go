package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/account"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/emails"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/events"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/owners"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/passwords"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/repairs"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/secondstep"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/sessions"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/signups"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/site"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/subscriptions"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/policies"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get(store.AccountPath, account.Show)

	route.Get("/checkout/orders/{order}", checkout.ShowOrder)
	route.Get("/checkout/orders/{order}/downloads/{download}", checkout.ShowDownload)
	route.Post("/checkout/orders/{order}/payments", checkout.StorePayment).Middleware(middleware.ThrottlePerMinute(20).WithBucket("checkout"))
	route.Post("/checkout/orders/{order}/reviews", checkout.StoreReview).Middleware(middleware.ThrottlePerMinute(20).WithBucket("reviews"))
	route.Get("/checkout/{cart}", checkout.Show)
	route.Post("/checkout/{cart}", checkout.Store).Middleware(middleware.ThrottlePerMinute(20).WithBucket("checkout"))

	subscribing := route.Middleware(middleware.ThrottlePerMinute(20).WithBucket("subscriptions"))
	route.Get("/subscriptions/{subscription}", subscriptions.Show)
	subscribing.Put("/subscriptions/{subscription}/address", subscriptions.UpdateAddress)
	subscribing.Post("/subscriptions/{subscription}/skips", subscriptions.StoreSkip)
	subscribing.Post("/subscriptions/{subscription}/pause", subscriptions.StorePause)
	subscribing.Delete("/subscriptions/{subscription}/pause", subscriptions.DestroyPause)
	subscribing.Post("/subscriptions/{subscription}/cancellation", subscriptions.StoreCancellation)
	subscribing.Post("/subscriptions/{subscription}/card", subscriptions.StoreCard)

	mine := route.Middleware(policies.WhileOn("repairs"))
	mine.Get("/repairs/{repair}", repairs.Show)
	mine.Post("/repairs/{repair}/answer", repairs.StoreAnswer).Middleware(middleware.ThrottlePerMinute(20).WithBucket("repairs"))
	mine.Post("/repairs/{repair}/payments", repairs.StorePayment).Middleware(middleware.ThrottlePerMinute(20).WithBucket("repairs"))

	route.Get("/email/{message}/cart", emails.ShowGoal)
	route.Get("/email/{message}/go", emails.ShowGoal)
	route.Get("/email/{message}/products/{product}", emails.ShowProduct)
	route.Get("/email/{message}/links/{block}", emails.ShowLink)
	route.Get("/email/{message}/unsubscribe", emails.Unsubscribe)
	route.Post("/email/{message}/unsubscribe", emails.StoreUnsubscribe)
	route.Get("/email-signup/{signup}", signups.Show)
	route.Post("/email-signup/{signup}", signups.Update)

	booking := middleware.ThrottlePerMinute(20).WithBucket("bookings")
	open := route.Middleware(policies.WhileOn("events"))
	open.Get("/book/{date}", events.Create)
	open.Post("/book/{date}", events.Store).Middleware(booking)
	// Tickets keep working for the people who have them...
	route.Get("/tickets/{booking}", events.Show)
	route.Get("/tickets/{booking}/codes/{ticket}", events.ShowCode)
	route.Get("/tickets/{booking}/passes/{ticket}/{wallet}", events.ShowPass)
	route.Post("/tickets/{booking}/cancellation", events.StoreCancellation).Middleware(booking)

	guest := route.Middleware(auth.RedirectIfAuthenticated{})
	coding := guest.Middleware(middleware.ThrottlePerMinute(10).WithBucket("second-step"))
	// The installed admin is about /admin, and signing in anywhere else would leave the app. Bookmarks
	// and pages that were open during an update still use the old addresses.
	for _, at := range []string{"/login", "/admin/login"} {
		show := guest.Get(at, sessions.Create)
		if at == "/admin/login" {
			show.Name("login")
		}
		guest.Post(at, sessions.Store)
		guest.Get(at+"/code", secondstep.Create)
		coding.Post(at+"/code", secondstep.Store)
		coding.Post(at+"/texts", secondstep.StoreText)
	}

	guest.Get("/admin/forgot-password", passwords.Create)
	guest.Post("/admin/forgot-password", passwords.Store).Middleware(middleware.ThrottlePerMinute(10).WithBucket("passwords"))
	// Someone may open their invitation where a colleague is signed in...
	route.Get("/admin/choose-password/{token}", passwords.Edit)
	route.Post("/admin/choose-password/{token}", passwords.Update).Middleware(middleware.ThrottlePerMinute(10).WithBucket("passwords"))

	guest.Get("/admin/first-account/{token}", owners.Create)
	guest.Post("/admin/first-account/{token}", owners.Store).Middleware(middleware.ThrottlePerMinute(10).WithBucket("passwords"))

	admin(route.Prefix("/admin").Middleware(auth.Authenticate{}, policies.SecondStep, policies.KeepPracticeOut, policies.InTheirStores))

	// The shop's own pages need no session. Without its cookies, a CDN can keep
	// them, and crawlers don't fill the sessions table.
	shop := route.Without(middleware.EncryptCookies{}, middleware.StartSession{}, middleware.ValidateCSRFToken{}, auth.Session[models.User]{}, access.Load{}, store.Choose{}, inertia.Middleware{}).
		Middleware(inertia.Middleware{ErrorPage: "Error"})
	shop.Get("/", site.Show)
	shop.Fallback(site.Show)
}
