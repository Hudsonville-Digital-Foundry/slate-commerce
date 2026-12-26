package routes

import (
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/account"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/applications"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/articles"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/campaigns"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/collections"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/companies"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/consignment"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/customers"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/dashboard"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/dashboards"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/discounts"
	adminevents "github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/events"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/flows"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/guides"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/imports"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/integrations"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/labels"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/listings"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/lookups"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/lots"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/modules"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/monitor"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/orders"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/parts"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/pauses"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/pricelists"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/prints"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/products"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/redirects"
	adminrepairs "github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/repairs"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/reports"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/reviews"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/rewards"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/segments"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/settings"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/singles"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/sites"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/social"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/staff"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/stores"
	adminsubscriptions "github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/subscriptions"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/syncs"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/taxcodes"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/texts"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/tradeins"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/updates"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/videos"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/emails"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/events"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/passwords"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/repairs"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/sessions"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/signups"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/site"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/subscriptions"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/policies"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

func Web(route *routing.Router, cfg *config.Config) {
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
	guest.Get("/login", sessions.Create).Name("login")
	guest.Post("/login", sessions.Store)

	guest.Get("/admin/forgot-password", passwords.Create)
	guest.Post("/admin/forgot-password", passwords.Store).Middleware(middleware.ThrottlePerMinute(10).WithBucket("passwords"))
	// Someone may open their invitation where a colleague is signed in...
	route.Get("/admin/choose-password/{token}", passwords.Edit)
	route.Post("/admin/choose-password/{token}", passwords.Update).Middleware(middleware.ThrottlePerMinute(10).WithBucket("passwords"))

	staffOnly := route.Prefix("/admin").Middleware(auth.Authenticate{})
	manager := policies.Require(policies.ManageStore())
	everyone(staffOnly)
	managers(staffOnly.Middleware(manager))
	desk := staffOnly.Middleware(policies.WhileOn("trade_ins"))
	desk.Get("/trade-ins", tradeins.Index)
	desk.Get("/trade-ins/create", tradeins.Create)
	desk.Post("/trade-ins", tradeins.Store).Limits(tradeInLimits)
	desk.Get("/trade-ins/{trade_in}", tradeins.Show)
	desk.Put("/trade-ins/{trade_in}", tradeins.Update).Limits(tradeInLimits)
	desk.Post("/trade-ins/{trade_in}/decision", tradeins.StoreDecision)
	desk.Middleware(manager).Post("/trade-ins/{trade_in}/lot", lots.StoreTradeIn)
	desk.Middleware(manager).Post("/trade-in-rates", tradeins.StoreRate)
	desk.Middleware(manager).Delete("/trade-in-rates/{trade_in_rate}", tradeins.DestroyRate)

	consigns := staffOnly.Middleware(policies.WhileOn("consignment"))
	consigns.Get("/consignments", consignment.Index)
	consigns.Get("/consignments/create", consignment.Create)
	consigns.Post("/consignments", consignment.Store).Limits(tradeInLimits)
	consigns.Get("/consignments/{consignment}", consignment.Show)
	consigns.Put("/consignments/{consignment}", consignment.Update)
	consigns.Post("/consignment-items/{item}/returns", consignment.StoreReturn)
	consigns.Post("/consignment-items/{item}/sales", consignment.StoreSale)
	consigns.Middleware(manager).Put("/consignment-items/{item}", consignment.UpdateItem)
	consigns.Middleware(manager).Get("/consignors", consignment.IndexOwners)
	consigns.Middleware(manager).Get("/consignors/{customer}", consignment.ShowOwner)
	consigns.Middleware(manager).Post("/consignors/{customer}/payouts", consignment.StorePayout)
	consigns.Middleware(manager).Post("/consignors/{customer}/corrections", consignment.StoreCorrection)

	bench := staffOnly.Middleware(policies.WhileOn("repairs"))
	bench.Get("/repairs", adminrepairs.Index)
	bench.Get("/repairs/create", adminrepairs.Create)
	bench.Post("/repairs", adminrepairs.Store).Timeout(time.Minute)
	bench.Get("/repairs/{repair}", adminrepairs.Show)
	bench.Put("/repairs/{repair}", adminrepairs.Update).Timeout(time.Minute)
	bench.Put("/repairs/{repair}/status", adminrepairs.UpdateStatus)
	bench.Post("/repairs/{repair}/notes", adminrepairs.StoreNote)
	bench.Post("/repairs/{repair}/payments", adminrepairs.StorePayment)
	bench.Get("/guides", guides.Index)
	bench.Get("/guides/create", guides.Create)
	bench.Get("/guides/matches", guides.IndexMatches)
	bench.Post("/guides", guides.Store)
	bench.Post("/guides/images", products.StoreImage)
	bench.Get("/guides/{repair_guide}", guides.Show)
	bench.Get("/guides/{repair_guide}/edit", guides.Edit)
	bench.Put("/guides/{repair_guide}", guides.Update)
	bench.Middleware(manager).Delete("/guides/{repair_guide}", guides.Destroy)
	bench.Get("/parts", parts.Index)
	bench.Get("/parts/orders", parts.IndexOrders)
	bench.Get("/parts/orders/create", parts.CreateOrder)
	bench.Post("/parts/orders", parts.StoreOrder)
	bench.Get("/parts/orders/{part_order}", parts.ShowOrder)
	bench.Delete("/parts/orders/{part_order}", parts.DestroyOrder)
	bench.Post("/parts/orders/{part_order}/receipts", parts.StoreReceipt)
	bench.Middleware(manager).Post("/parts", parts.Store)
	bench.Middleware(manager).Put("/parts/{part}", parts.Update)
	bench.Middleware(manager).Delete("/parts/{part}", parts.Destroy)
	bench.Middleware(manager).Post("/suppliers", parts.StoreSupplier)
	bench.Middleware(manager).Put("/suppliers/{supplier}", parts.UpdateSupplier)

	points := staffOnly.Middleware(policies.WhileOn("rewards"))
	points.Get("/rewards", rewards.Index)
	points.Get("/rewards/customers/{customer}", rewards.Show)
	points.Post("/rewards/customers/{customer}/redemptions", rewards.StoreRedemption)
	points.Middleware(manager).Post("/rewards/customers/{customer}/adjustments", rewards.StoreAdjustment)
	points.Middleware(manager).Put("/rewards/program", rewards.UpdateProgram)
	points.Put("/rewards/customers/{customer}/birthday", rewards.UpdateBirthday)
	points.Post("/rewards/customers/{customer}/referral", rewards.StoreReferral)
	points.Middleware(manager).Post("/rewards/levels", rewards.StoreLevel)
	points.Middleware(manager).Put("/rewards/levels/{level}", rewards.UpdateLevel)
	points.Middleware(manager).Delete("/rewards/levels/{level}", rewards.DestroyLevel)
	points.Middleware(manager).Post("/rewards", rewards.Store)
	points.Middleware(manager).Put("/rewards/{reward}", rewards.Update)
	points.Middleware(manager).Delete("/rewards/{reward}", rewards.Destroy)

	printing := staffOnly.Middleware(policies.WhileOn("bambuddy"))
	printing.Get("/prints", prints.Index)
	printing.Post("/orders/{order}/prints", prints.Store)
	printing.Post("/prints/{print_job}/retries", prints.StoreRetry)
	printing.Delete("/prints/{print_job}", prints.Destroy)
	printing.Middleware(manager).Get("/print-files", prints.IndexFiles)
	printing.Middleware(manager).Post("/print-files", prints.StoreFile)
	printing.Middleware(manager).Get("/print-files/library", prints.IndexLibrary)
	printing.Middleware(manager).Get("/print-files/library/{file}", prints.ShowLibraryFile)
	printing.Middleware(manager).Put("/print-files/{print_file}", prints.UpdateFile)
	printing.Middleware(manager).Delete("/print-files/{print_file}", prints.DestroyFile)

	owners(staffOnly.Middleware(policies.Require(policies.ManageInstallation())))

	// The shop's own pages need no session. Without its cookies, a CDN can keep
	// them, and crawlers don't fill the sessions table.
	shop := route.Without(middleware.EncryptCookies{}, middleware.StartSession{}, middleware.ValidateCSRFToken{}, auth.Session[models.User]{}, store.Choose{}, inertia.Middleware{}).
		Middleware(inertia.Middleware{ErrorPage: "Error"})
	shop.Get("/", site.Show)
	shop.Fallback(site.Show)
}

// tradeInLimits leaves room for a box full of single cards.
var tradeInLimits = web.Limits{Fields: 20_000}

// answerTimeout leaves room for a report to wait until others are done.
const answerTimeout = time.Minute

func everyone(route *routing.Router) {
	route.Get("/", dashboard.Show).Name("admin.dashboard")
	route.Post("/logout", sessions.Destroy)

	route.Get("/account", account.Show)
	route.Put("/account/alerts", account.UpdateAlerts)
	route.Put("/account/password", account.UpdatePassword)

	route.Get("/orders", orders.Index)
	route.Get("/orders/{order}", orders.Show)
	route.Put("/orders/{order}", orders.Update)
	route.Post("/orders/{order}/fulfillments", orders.StoreFulfillment)
	route.Post("/orders/{order}/label-quotes", labels.StoreQuote).Timeout(90 * time.Second)
	route.Post("/orders/{order}/labels", labels.Store).Timeout(90 * time.Second)
	route.Get("/orders/{order}/labels/{label}", labels.Show).Timeout(90 * time.Second)
	route.Delete("/orders/{order}/labels/{label}", labels.Destroy).Timeout(3 * time.Minute)

	route.Get("/reports", reports.Index)
	route.Post("/reports", reports.Store)
	route.Get("/reports/create", reports.Create)
	route.Get("/reports/marks", reports.IndexMarks)
	route.Get("/reports/suggestions", reports.IndexSuggestions).Timeout(answerTimeout)
	route.Post("/reports/previews", reports.StorePreview).Timeout(answerTimeout)
	route.Get("/reports/{report}", reports.Show)
	route.Put("/reports/{report}", reports.Update)
	route.Delete("/reports/{report}", reports.Destroy)
	route.Get("/reports/{report}/edit", reports.Edit)
	route.Get("/reports/{report}/answer", reports.ShowAnswer).Timeout(answerTimeout)
	route.Get("/reports/{report}/rows.csv", reports.Export).Timeout(answerTimeout)
	route.Post("/dashboards", dashboards.Store)
	route.Get("/dashboards/{dashboard}", dashboards.Show)
	route.Put("/dashboards/{dashboard}", dashboards.Update)
	route.Delete("/dashboards/{dashboard}", dashboards.Destroy)

	calendar := route.Middleware(policies.WhileOn("events"))
	calendar.Get("/events", adminevents.Index)
	calendar.Get("/events/dates/{date}", adminevents.Show)
	calendar.Post("/events/dates/{date}/bookings", adminevents.StoreBooking)
	calendar.Get("/check-in/worker.js", adminevents.ShowWorker)
	calendar.Get("/check-in/{date}", adminevents.CheckIn)
	calendar.Post("/check-in/{date}/scans", adminevents.StoreScans)

	route.Get("/lookups/customers", lookups.IndexCustomers)
	route.Post("/lookups/customers", lookups.StoreCustomer)
	route.Get("/lookups/variants", lookups.IndexVariants)

	route.Get("/inventory", inventory.Index)
	route.Put("/inventory", inventory.Update)
	route.Get("/inventory/{variant}", inventory.Show)
}

func managers(route *routing.Router) {
	route.Get("/orders/create", orders.Create)
	route.Get("/orders/variants", orders.IndexVariants)
	route.Post("/orders/quotes", orders.StoreQuote)
	route.Post("/orders", orders.Store)
	route.Post("/orders/{order}/payments", orders.StorePayment)
	route.Post("/orders/{order}/reminders", orders.StoreReminder)
	route.Post("/orders/{order}/refunds", orders.StoreRefund)
	route.Post("/orders/{order}/cancel", orders.Cancel)

	route.Get("/products", products.Index)
	route.Get("/products/create", products.Create)
	route.Post("/products", products.Store).Limits(productLimits)
	route.Post("/products/images", products.StoreImage)
	route.Post("/products/downloads", products.StoreDownload).Limits(downloadLimits).Timeout(downloadTimeout)
	route.Post("/videos", videos.Store).Limits(videoLimits).Timeout(downloadTimeout)
	route.Get("/videos/{video}", videos.Show)
	route.Post("/videos/{video}/conversions", videos.StoreConversion)
	route.Get("/products/{product}", products.Edit)
	route.Put("/products/{product}", products.Update).Limits(productLimits)
	route.Delete("/products/{product}", products.Destroy)

	route.Get("/products/{product}/listings/{connection}", listings.Edit)
	route.Put("/products/{product}/listings/{connection}", listings.Update)
	route.Delete("/listings/{listing}", listings.Destroy)
	route.Get("/listings/{connection}/categories", listings.IndexCategories)
	route.Get("/listings/{connection}/requirements", listings.ShowRequirements)

	cards := route.Middleware(policies.WhileOn("singles"))
	cards.Get("/singles", singles.Index)
	cards.Get("/singles/create", singles.Create)
	cards.Get("/singles/card", singles.ShowCard)
	cards.Post("/singles", singles.Store)
	cards.Put("/singles/following", singles.UpdateFollowing)
	cards.Get("/singles/pricing", singles.EditPricing)
	cards.Put("/singles/pricing", singles.UpdatePricing)
	cards.Get("/singles/lots", lots.Index)
	cards.Post("/singles/lots", lots.Store)
	cards.Get("/singles/lots/{lot}", lots.Show)
	cards.Put("/singles/lots/{lot}", lots.Update)
	cards.Delete("/singles/lots/{lot}", lots.Destroy)
	cards.Get("/singles/lots/{lot}/cards.csv", lots.ExportCards)
	cards.Post("/singles/lots/{lot}/cards", lots.StoreCards)
	cards.Put("/singles/lots/{lot}/cards/{card}", lots.UpdateCard)
	cards.Post("/singles/lots/{lot}/sale", lots.StoreSale)
	cards.Delete("/singles/lots/{lot}/sale", lots.DestroySale)
	cards.Post("/singles/lots/{lot}/order-quotes", lots.StoreQuote)
	cards.Post("/singles/lots/{lot}/order", lots.StoreOrder)
	cards.Post("/singles/lots/{lot}/copies", lots.StoreCopy)
	cards.Put("/singles/{single}", singles.Update)

	route.Get("/tax-codes", taxcodes.Index)

	route.Get("/collections", collections.Index)
	route.Post("/collections", collections.Store)
	route.Get("/collections/create", collections.Create)
	route.Post("/collections/counts", collections.StoreCount)
	route.Get("/collections/{collection}", collections.Edit)
	route.Put("/collections/{collection}", collections.Update)
	route.Delete("/collections/{collection}", collections.Destroy)
	route.Post("/collections/{collection}/products", collections.StoreProduct)
	route.Delete("/collections/{collection}/products/{product}", collections.DestroyProduct)

	route.Get("/customers", customers.Index)
	route.Get("/customers/{customer}", customers.Show)
	route.Put("/customers/{customer}", customers.Update)
	route.Post("/customers/{customer}/credit", customers.StoreCredit)

	recurring := route.Middleware(policies.WhileOn("subscriptions"))
	recurring.Get("/subscriptions", adminsubscriptions.Index)
	recurring.Get("/subscription-plans", adminsubscriptions.IndexPlans)
	recurring.Post("/subscription-plans", adminsubscriptions.StorePlan)
	recurring.Put("/subscription-plans/{subscription_plan}", adminsubscriptions.UpdatePlan)
	recurring.Delete("/subscription-plans/{subscription_plan}", adminsubscriptions.DestroyPlan)
	recurring.Get("/subscriptions/{subscription}", adminsubscriptions.Show)
	recurring.Post("/subscriptions/{subscription}/skips", adminsubscriptions.StoreSkip)
	recurring.Post("/subscriptions/{subscription}/pause", adminsubscriptions.StorePause)
	recurring.Delete("/subscriptions/{subscription}/pause", adminsubscriptions.DestroyPause)
	recurring.Post("/subscriptions/{subscription}/cancellation", adminsubscriptions.StoreCancellation)

	business := route.Middleware(policies.WhileOn("wholesale"))
	business.Get("/wholesale", companies.Index)
	business.Post("/wholesale/accounts", companies.Store)
	business.Get("/wholesale/accounts/{company}", companies.Show)
	business.Put("/wholesale/accounts/{company}", companies.Update)
	business.Delete("/wholesale/accounts/{company}", companies.Destroy)
	business.Post("/wholesale/accounts/{company}/price-list", companies.StorePriceList)
	business.Post("/wholesale/accounts/{company}/people", companies.StorePerson)
	business.Delete("/wholesale/accounts/{company}/people/{customer}", companies.DestroyPerson)

	business.Get("/wholesale/applications", applications.Index)
	business.Put("/wholesale/applications/settings", applications.UpdateSettings)
	business.Get("/wholesale/applications/{company_application}", applications.Show)
	business.Delete("/wholesale/applications/{company_application}", applications.Destroy)
	business.Post("/wholesale/applications/{company_application}/approval", applications.StoreApproval)
	business.Post("/wholesale/applications/{company_application}/rejection", applications.StoreRejection)

	business.Get("/wholesale/price-lists", pricelists.Index)
	business.Post("/wholesale/price-lists", pricelists.Store)
	business.Get("/wholesale/price-lists/{price_list}", pricelists.Show)
	business.Put("/wholesale/price-lists/{price_list}", pricelists.Update)
	business.Delete("/wholesale/price-lists/{price_list}", pricelists.Destroy)
	business.Get("/wholesale/price-lists/{price_list}/products/{product}", pricelists.ShowProduct)
	business.Put("/wholesale/price-lists/{price_list}/products/{product}", pricelists.UpdateProduct).Limits(productLimits)

	route.Get("/reviews", reviews.Index)
	route.Put("/reviews/{review}", reviews.Update)
	route.Delete("/reviews/{review}", reviews.Destroy)

	route.Put("/customers/{customer}/subscription", customers.UpdateSubscription)

	route.Get("/marketing", marketing.Index)
	route.Put("/marketing/settings", marketing.UpdateSettings)
	route.Get("/marketing/flows/{flow}", flows.Show)
	route.Put("/marketing/flows/{flow}", flows.Update)
	route.Post("/marketing/flows/{flow}/steps", flows.StoreStep)
	route.Put("/marketing/steps/{step}", flows.UpdateStep)
	route.Delete("/marketing/steps/{step}", flows.DestroyStep)
	route.Get("/marketing/steps/{step}/preview", flows.ShowPreview)
	route.Post("/marketing/steps/{step}/tests", flows.StoreTest)
	route.Put("/marketing/webhook", marketing.UpdateWebhook)
	route.Get("/marketing/products", campaigns.IndexProducts)
	route.Get("/marketing/campaigns", campaigns.Index)
	route.Post("/marketing/campaigns", campaigns.Store)
	route.Post("/marketing/previews", campaigns.StorePreview)
	route.Get("/marketing/campaigns/{campaign}", campaigns.Show)
	route.Put("/marketing/campaigns/{campaign}", campaigns.Update)
	route.Delete("/marketing/campaigns/{campaign}", campaigns.Destroy)
	route.Get("/marketing/campaigns/{campaign}/preview", campaigns.ShowPreview)
	route.Post("/marketing/campaigns/{campaign}/copies", campaigns.StoreCopy)
	route.Post("/marketing/campaigns/{campaign}/tests", campaigns.StoreTest)
	route.Post("/marketing/campaigns/{campaign}/schedule", campaigns.StoreSchedule)
	route.Delete("/marketing/campaigns/{campaign}/schedule", campaigns.DestroySchedule)
	route.Get("/marketing/segments", segments.Index)
	route.Post("/marketing/segments", segments.Store)
	route.Post("/marketing/segments/counts", segments.StoreCount)
	route.Put("/marketing/segments/{segment}", segments.Update)
	route.Delete("/marketing/segments/{segment}", segments.Destroy)
	route.Get("/marketing/texts", texts.Index)
	route.Put("/marketing/texts/settings", texts.UpdateSettings)
	route.Post("/marketing/texts/stops", texts.StoreStop)
	route.Post("/marketing/texts/campaigns", texts.StoreCampaign)
	route.Put("/marketing/texts/campaigns/{campaign}", texts.UpdateCampaign)
	route.Delete("/marketing/texts/campaigns/{campaign}", texts.DestroyCampaign)
	route.Post("/marketing/texts/campaigns/{campaign}/schedule", texts.StoreSchedule)
	route.Delete("/marketing/texts/campaigns/{campaign}/schedule", texts.DestroySchedule)
	route.Get("/marketing/social", social.Index)
	route.Get("/marketing/social/products/{product}", social.ShowProduct)
	route.Get("/marketing/social/posts/create", social.Create)
	route.Post("/marketing/social/posts", social.Store)
	route.Get("/marketing/social/posts/{post}", social.Show)
	route.Put("/marketing/social/posts/{post}", social.Update)
	route.Delete("/marketing/social/posts/{post}", social.Destroy)
	route.Post("/marketing/social/posts/{post}/copies", social.StoreCopy)
	route.Delete("/marketing/social/posts/{post}/schedule", social.DestroySchedule)
	route.Post("/marketing/social/posts/{post}/retries", social.StoreRetry)

	route.Get("/discounts", discounts.Index)
	route.Post("/discounts", discounts.Store)
	route.Put("/discounts/{discount}", discounts.Update)
	route.Delete("/discounts/{discount}", discounts.Destroy)

	route.Get("/import", imports.Index)
	route.Post("/import", imports.Store).Limits(web.Limits{Uploads: 64 << 20}).Timeout(15 * time.Minute)
	route.Post("/import/woocommerce", imports.StoreWooCommerce)
	route.Post("/import/collections", imports.StoreCollections).Timeout(15 * time.Minute)

	route.Get("/sync", syncs.Index)
	route.Get("/sync/products", syncs.IndexProducts)
	route.Get("/sync/products/{product}", syncs.ShowProduct)
	route.Put("/sync/products/{product}", syncs.UpdateProduct)
	route.Post("/sync/products/{product}/retries", syncs.StoreRetry)
	route.Get("/sync/matches", syncs.IndexMatches)
	route.Post("/sync/matches", syncs.StoreMatch)
	route.Post("/sync/matches/suggested", syncs.StoreSuggested)
	route.Post("/sync/matches/distinct", syncs.StoreDistinct)
	route.Get("/sync/comparison", syncs.IndexComparison)
	route.Get("/sync/jobs", syncs.IndexJobs)
	route.Get("/sync/jobs/{job}", syncs.ShowJob)
	route.Post("/sync/connections/{connection}/reads", syncs.StoreRead)

	route.Get("/website", articles.Index)
	route.Get("/website/articles/create", articles.Create)
	route.Post("/website/articles", articles.Store)
	route.Get("/website/articles/{article}", articles.Show)
	route.Put("/website/articles/{article}", articles.Update)
	route.Delete("/website/articles/{article}", articles.Destroy)
	route.Delete("/website/articles/{article}/publication", articles.DestroyPublication)
	route.Post("/website/articles/{article}/campaigns", articles.StoreCampaign)
	route.Post("/website/articles/{article}/social-posts", articles.StoreSocialPost)

	calendar := route.Middleware(policies.WhileOn("events"))
	calendar.Put("/events/dates/{date}", adminevents.Update)
	calendar.Post("/events/dates/{date}/cancellation", adminevents.StoreCancellation)
	calendar.Delete("/events/dates/{date}/cancellation", adminevents.DestroyCancellation)
	calendar.Post("/website/articles/{article}/dates", adminevents.Store)
	calendar.Delete("/events/bookings/{booking}", adminevents.DestroyBooking)
	calendar.Delete("/events/bookings/{booking}/tickets/{ticket}", adminevents.DestroyTicket)

	route.Get("/redirects", redirects.Index)
	route.Post("/redirects", redirects.Store)
	route.Post("/redirects/usual", redirects.StoreUsual)
	route.Put("/redirects/{redirect}", redirects.Update)
	route.Delete("/redirects/{redirect}", redirects.Destroy)

	route.Get("/settings", settings.Index)
	route.Put("/settings/storefront", settings.UpdateStorefront)
	route.Put("/settings/taxes", settings.UpdateTaxes)
	route.Post("/settings/locations", settings.SaveLocation)
	route.Put("/settings/locations/{location}", settings.SaveLocation)
	route.Delete("/settings/locations/{location}", settings.DestroyLocation)
	route.Post("/settings/boxes", settings.SaveBox)
	route.Put("/settings/boxes/{box}", settings.SaveBox)
	route.Delete("/settings/boxes/{box}", settings.DestroyBox)
	route.Post("/settings/shipping-rates", settings.SaveShippingRate)
	route.Put("/settings/shipping-rates/{shipping_rate}", settings.SaveShippingRate)
	route.Delete("/settings/shipping-rates/{shipping_rate}", settings.DestroyShippingRate)
	route.Post("/settings/tax-rates", settings.SaveTaxRate)
	route.Put("/settings/tax-rates/{tax_rate}", settings.SaveTaxRate)
	route.Delete("/settings/tax-rates/{tax_rate}", settings.DestroyTaxRate)
}

func owners(route *routing.Router) {
	route.Get("/modules", modules.Index)
	route.Put("/modules/{module}", modules.Update)
	route.Post("/modules/industries/{industry}", modules.StoreIndustry)

	route.Get("/sync/connections/create", syncs.CreateConnection)
	route.Post("/sync/connections", syncs.StoreConnection)
	route.Get("/sync/connections/{connection}", syncs.EditConnection)
	route.Put("/sync/connections/{connection}", syncs.UpdateConnection)
	route.Delete("/sync/connections/{connection}", syncs.DestroyConnection)
	route.Put("/sync/connections/{connection}/switches", syncs.UpdateSwitches)
	route.Post("/sync/connections/{connection}/approvals", syncs.StoreApproval)
	route.Put("/sync/connections/{connection}/places", syncs.UpdatePlaces)
	route.Get("/sync/connections/{connection}/sign-in", syncs.CreateSignIn)
	route.Get("/sync/authorized", syncs.StoreSignIn)
	route.Get("/sync/rules", syncs.EditRules)
	route.Put("/sync/rules", syncs.UpdateRules)

	route.Get("/marketing/social/accounts/create", social.CreateAccount)
	route.Post("/marketing/social/accounts", social.StoreAccount)
	route.Get("/marketing/social/accounts/{account}", social.EditAccount)
	route.Put("/marketing/social/accounts/{account}", social.UpdateAccount)
	route.Delete("/marketing/social/accounts/{account}", social.DestroyAccount)
	route.Get("/marketing/social/accounts/{account}/sign-in", social.CreateSignIn)
	route.Get("/marketing/social/authorized", social.StoreSignIn)

	tickets := route.Middleware(policies.WhileOn("events"))
	tickets.Get("/events/wallets", adminevents.EditWallets)
	tickets.Get("/events/wallets/apple/request", adminevents.ShowAppleRequest)
	tickets.Post("/events/wallets/apple", adminevents.UpdateApple)
	tickets.Delete("/events/wallets/apple", adminevents.DestroyApple)
	tickets.Post("/events/wallets/google", adminevents.UpdateGoogle)
	tickets.Delete("/events/wallets/google", adminevents.DestroyGoogle)

	route.Get("/monitor", monitor.Show)

	route.Get("/updates", updates.Show)
	route.Post("/updates", updates.Store)
	route.Put("/updates", updates.Update)
	route.Get("/updates/progress", updates.ShowProgress)
	route.Post("/updates/looks", updates.StoreLook)

	route.Get("/stores", stores.Index)
	route.Post("/stores", stores.Store)
	route.Put("/stores/{store}", stores.Update)
	route.Delete("/stores/{store}", stores.Destroy)

	route.Get("/pause", pauses.Show)
	route.Delete("/pause", pauses.Destroy)

	route.Get("/staff", staff.Index)
	route.Post("/staff", staff.Store)
	route.Put("/staff/{user}", staff.Update)
	route.Delete("/staff/{user}", staff.Destroy)
	route.Post("/staff/{user}/invitations", staff.StoreInvitation)

	route.Get("/integrations", integrations.Index)
	route.Post("/integrations/keys", integrations.StoreKey)
	route.Delete("/integrations/keys/{key}", integrations.DestroyKey)
	route.Post("/integrations/endpoints", integrations.StoreEndpoint)
	route.Delete("/integrations/endpoints/{endpoint}", integrations.DestroyEndpoint)
	route.Post("/integrations/deliveries/{delivery}/retry", integrations.Retry)

	route.Get("/site", sites.Index)
	route.Post("/site", sites.Store).Limits(web.Limits{Uploads: sites.UploadLimit}).Timeout(10 * time.Minute)
	route.Post("/site/releases/{release}/activate", sites.Activate)
	route.Delete("/site", sites.Deactivate)
}
