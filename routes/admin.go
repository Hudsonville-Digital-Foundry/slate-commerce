package routes

import (
	"time"

	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/account"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/applications"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/articles"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/assistants"
	adminbackupkeys "github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/backupkeys"
	adminbackupplaces "github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/backupplaces"
	adminbackupplans "github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/backupplans"
	adminbackups "github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/backups"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/brandfiles"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/branding"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/campaigns"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/campaigntemplates"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/collections"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/companies"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/consignment"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/customers"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/dashboard"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/dashboards"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/discounts"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/email"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/emaildesigns"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/emailtests"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/emailwebhooks"
	adminevents "github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/events"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/filemoves"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/flows"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/guides"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/imports"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/integrations"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/labels"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/listings"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/locations"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/lookups"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/lots"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/marketingaccounts"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/marketingsettings"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/modules"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/monitor"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/orders"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/parts"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/pauses"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/previews"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/pricelists"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/prints"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/products"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/redirects"
	adminrepairs "github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/repairs"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/reportemails"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/reports"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/reviews"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/rewards"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/roles"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/scans"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/segments"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/settings"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/setup"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/singles"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/sites"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/social"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/staff"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/storage"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/stores"
	adminsubscriptions "github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/subscriptions"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/syncs"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/taxcodes"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/taxes"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/tcgplayer"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/texts"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/tours"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/tradeins"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/updates"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/videos"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/websitesettings"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/whatsnew"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/sessions"
	"github.com/hudsonville-digital-foundry/slate-commerce/policies"
	"github.com/hudsonville-digital-foundry/slate-commerce/readiness"
)

// admin holds the pages for staff. Each route names the permission it takes, so
// that a role gives the same access to a page as to what the page does.
func admin(route *routing.Router) {
	everyoneRoutes(route)
	lookupRoutes(route)
	reportRoutes(route)
	orderRoutes(route)
	productRoutes(route)
	inventoryRoutes(route)
	singleRoutes(route)
	discountRoutes(route)
	reviewRoutes(route)
	customerRoutes(route)
	subscriptionRoutes(route)
	wholesaleRoutes(route)
	rewardRoutes(route)
	tradeInRoutes(route)
	consignmentRoutes(route)
	repairRoutes(route)
	printRoutes(route)
	eventRoutes(route)
	marketingRoutes(route)
	websiteRoutes(route)
	syncRoutes(route)
	setupRoutes(route)
}

// cardFileLimits leaves room for everything that TCGplayer sells of a game.
var cardFileLimits = web.Limits{Uploads: 100 << 20}

// scanTimeout covers asking the scanner, a card catalog, and a price source.
const scanTimeout = 2 * time.Minute

// tradeInLimits leaves room for a box full of single cards.
var tradeInLimits = web.Limits{Fields: 20_000}

// everyoneRoutes are for everyone who is signed in, whatever their role.
func everyoneRoutes(route *routing.Router) {
	route.Get("/", dashboard.Show).Name("admin.dashboard")
	route.Post("/logout", sessions.Destroy)

	route.Get("/whats-new", whatsnew.Index)
	route.Get("/practice", tours.Show)
	route.Get("/practice/{page...}", tours.Show)
	route.Put("/tour", tours.Update)

	route.Get("/account", account.Show)
	route.Put("/account/alerts", account.UpdateAlerts)
	route.Put("/account/password", account.UpdatePassword)

	route.Get("/second-step", account.CreateSecondStep)
	proving := route.Middleware(middleware.ThrottlePerMinute(10).WithBucket("second-step"))
	proving.Post("/account/second-step/setup", account.StoreSecondStepSetup)
	route.Delete("/account/second-step/setup", account.DestroySecondStepSetup)
	proving.Put("/account/second-step", account.UpdateSecondStep)
	proving.Delete("/account/second-step", account.DestroySecondStep)
	proving.Post("/account/backup-codes", account.StoreBackupCodes)
}

// lookupRoutes find things while staff fill in a form about something else.
func lookupRoutes(route *routing.Router) {
	people := route.Middleware(policies.RequireAny(access.ViewCustomers, access.CreateOrders, access.TakeTradeIns, access.TakeConsignment, access.WorkOnRepairs, access.ViewRewards, access.WorkOnEvents, access.ManageWholesale))
	adding := route.Middleware(policies.RequireAny(access.EditCustomers, access.CreateOrders, access.TakeTradeIns, access.TakeConsignment, access.WorkOnRepairs, access.UseRewards, access.WorkOnEvents, access.ManageWholesale))
	things := route.Middleware(policies.RequireAny(access.ViewProducts, access.ViewInventory, access.CreateOrders, access.TakeTradeIns, access.TakeConsignment, access.WorkOnRepairs, access.ManagePrints))
	pictures := route.Middleware(policies.RequireAny(access.EditProducts, access.ManageSingles, access.ManageWebsite, access.ManageMarketing))

	people.Get("/lookups/customers", lookups.IndexCustomers)
	adding.Post("/lookups/customers", lookups.StoreCustomer)
	things.Get("/lookups/variants", lookups.IndexVariants)
	route.Middleware(policies.RequireAny(access.ManageDiscounts, access.ManageRewards)).Get("/lookups/goods", lookups.IndexGoods)

	pictures.Post("/products/images", products.StoreImage)
}

// answerTimeout leaves room for a report to wait until others are done.
const answerTimeout = time.Minute

// reportRoutes only take the permission to see reports. What else someone may see
// decides what is in them, each time they look.
func reportRoutes(route *routing.Router) {
	see := route.Middleware(policies.Require(access.ViewReports))

	see.Get("/reports", reports.Index)
	see.Post("/reports", reports.Store)
	see.Get("/reports/create", reports.Create)
	see.Get("/reports/marks", reports.IndexMarks)
	see.Get("/reports/suggestions", reports.IndexSuggestions).Timeout(answerTimeout)
	see.Post("/reports/previews", reports.StorePreview).Timeout(answerTimeout)
	see.Get("/reports/{report}", reports.Show)
	see.Put("/reports/{report}", reports.Update)
	see.Delete("/reports/{report}", reports.Destroy)
	see.Get("/reports/{report}/edit", reports.Edit)
	see.Get("/reports/{report}/answer", reports.ShowAnswer).Timeout(answerTimeout)
	see.Get("/reports/{report}/rows.csv", reports.Export).Timeout(answerTimeout)
	see.Post("/dashboards", dashboards.Store)
	see.Get("/dashboards/{dashboard}", dashboards.Show)
	see.Put("/dashboards/{dashboard}", dashboards.Update)
	see.Delete("/dashboards/{dashboard}", dashboards.Destroy)
	see.Post("/reports/{report}/emails", reportemails.StoreForReport)
	see.Post("/dashboards/{dashboard}/emails", reportemails.StoreForDashboard)
	see.Put("/report-emails/{email}", reportemails.Update)
	see.Delete("/report-emails/{email}", reportemails.Destroy)
	see.Post("/report-emails/{email}/tests", reportemails.StoreTest)
}

func orderRoutes(route *routing.Router) {
	see := route.Middleware(policies.Require(access.ViewOrders))
	send := route.Middleware(policies.Require(access.SendOrders))
	enter := route.Middleware(policies.Require(access.CreateOrders))
	refund := route.Middleware(policies.Require(access.RefundOrders))

	see.Get("/orders", orders.Index)
	see.Get("/orders/{order}", orders.Show)
	send.Put("/orders/{order}", orders.Update)
	send.Post("/orders/{order}/fulfillments", orders.StoreFulfillment)
	send.Post("/orders/{order}/label-quotes", labels.StoreQuote).Timeout(90 * time.Second)
	send.Post("/orders/{order}/labels", labels.Store).Timeout(90 * time.Second)
	send.Get("/orders/{order}/labels/{label}", labels.Show).Timeout(90 * time.Second)
	send.Delete("/orders/{order}/labels/{label}", labels.Destroy).Timeout(3 * time.Minute)
	enter.Get("/orders/create", orders.Create)
	enter.Get("/orders/variants", orders.IndexVariants)
	enter.Post("/orders/quotes", orders.StoreQuote)
	enter.Post("/orders", orders.Store)
	enter.Post("/orders/{order}/payments", orders.StorePayment)
	enter.Post("/orders/{order}/reminders", orders.StoreReminder)
	refund.Post("/orders/{order}/refunds", orders.StoreRefund)
	refund.Post("/orders/{order}/cancel", orders.Cancel)
}

func productRoutes(route *routing.Router) {
	see := route.Middleware(policies.Require(access.ViewProducts))
	change := route.Middleware(policies.Require(access.EditProducts))

	see.Get("/products", products.Index)
	change.Get("/products/create", products.Create)
	change.Post("/products", products.Store).Limits(productLimits)
	change.Post("/products/downloads", products.StoreDownload).Limits(downloadLimits).Timeout(downloadTimeout)

	change.Post("/videos", videos.Store).Limits(videoLimits).Timeout(downloadTimeout)
	change.Get("/videos/{video}", videos.Show)
	change.Post("/videos/{video}/conversions", videos.StoreConversion)

	see.Get("/products/{product}", products.Edit)
	see.Get("/products/{product}/preview", previews.Show)
	change.Put("/products/{product}", products.Update).Limits(productLimits)
	change.Delete("/products/{product}", products.Destroy)
	change.Get("/products/{product}/listings/{connection}", listings.Edit)
	change.Put("/products/{product}/listings/{connection}", listings.Update)

	change.Delete("/listings/{listing}", listings.Destroy)
	change.Get("/listings/{connection}/categories", listings.IndexCategories)
	change.Get("/listings/{connection}/requirements", listings.ShowRequirements)

	change.Get("/tax-codes", taxcodes.Index)

	see.Get("/collections", collections.Index)
	change.Post("/collections", collections.Store)
	change.Get("/collections/create", collections.Create)
	change.Post("/collections/counts", collections.StoreCount)
	see.Get("/collections/{collection}", collections.Edit)
	change.Put("/collections/{collection}", collections.Update)
	change.Delete("/collections/{collection}", collections.Destroy)
	change.Post("/collections/{collection}/products", collections.StoreProduct)
	change.Delete("/collections/{collection}/products/{product}", collections.DestroyProduct)
}

func inventoryRoutes(route *routing.Router) {
	see := route.Middleware(policies.Require(access.ViewInventory))
	count := route.Middleware(policies.Require(access.CountInventory))

	see.Get("/inventory", inventory.Index)
	count.Put("/inventory", inventory.Update)
	see.Get("/inventory/{variant}", inventory.Show)
}

func singleRoutes(route *routing.Router) {
	route = route.Middleware(policies.WhileOn("singles"))
	see := route.Middleware(policies.Require(access.ViewSingles))
	change := route.Middleware(policies.Require(access.ManageSingles))
	lot := route.Middleware(policies.Require(access.ViewSingles, access.ViewCosts))
	changeLot := route.Middleware(policies.Require(access.ManageSingles, access.ViewCosts))
	sell := route.Middleware(policies.Require(access.ManageSingles, access.ViewCosts, access.CreateOrders))

	see.Get("/singles", singles.Index)
	change.Get("/singles/create", singles.Create)
	change.Get("/singles/card", singles.ShowCard)
	change.Post("/singles", singles.Store)
	change.Put("/singles/following", singles.UpdateFollowing)
	change.Get("/singles/pricing", singles.EditPricing)
	change.Put("/singles/pricing", singles.UpdatePricing)
	lot.Get("/singles/lots", lots.Index)
	changeLot.Post("/singles/lots", lots.Store)
	lot.Get("/singles/lots/{lot}", lots.Show)
	changeLot.Put("/singles/lots/{lot}", lots.Update)
	changeLot.Delete("/singles/lots/{lot}", lots.Destroy)
	lot.Get("/singles/lots/{lot}/cards.csv", lots.ExportCards)
	changeLot.Post("/singles/lots/{lot}/cards", lots.StoreCards)
	changeLot.Put("/singles/lots/{lot}/cards/{card}", lots.UpdateCard)
	changeLot.Post("/singles/lots/{lot}/sale", lots.StoreSale)
	changeLot.Delete("/singles/lots/{lot}/sale", lots.DestroySale)
	sell.Post("/singles/lots/{lot}/order-quotes", lots.StoreQuote)
	sell.Post("/singles/lots/{lot}/order", lots.StoreOrder)
	changeLot.Post("/singles/lots/{lot}/copies", lots.StoreCopy)
	change.Get("/singles/scans", scans.Index)
	change.Post("/singles/scans", scans.Store).Timeout(scanTimeout)
	change.Delete("/singles/scans", scans.DestroyAll)
	change.Get("/singles/scans/cards", scans.SearchCards)
	change.Post("/singles/scans/intake", scans.StoreIntake).Timeout(scanTimeout)
	change.Put("/singles/scans/{scan}", scans.Update)
	change.Put("/singles/scans/{scan}/card", scans.UpdateCard)
	change.Delete("/singles/scans/{scan}", scans.Destroy)
	route.Middleware(policies.WhileOn("trade_ins"), policies.Require(access.ManageSingles, access.TakeTradeIns)).
		Post("/singles/scans/offer", scans.StoreOffer).Timeout(scanTimeout)
	change.Put("/singles/{single}", singles.Update)

	tcg := change.Middleware(policies.WhileOn("tcgplayer"))
	tcg.Get("/singles/tcgplayer", tcgplayer.Index)
	tcg.Put("/singles/tcgplayer/settings", tcgplayer.UpdateSettings)
	tcg.Post("/singles/tcgplayer/files", tcgplayer.Store).Limits(cardFileLimits)
	tcg.Put("/singles/tcgplayer/files/{file}", tcgplayer.Update)
	tcg.Put("/singles/tcgplayer/files/{file}/sales", tcgplayer.UpdateSales).Limits(tradeInLimits)
	tcg.Get("/singles/tcgplayer/files/{file}/upload.csv", tcgplayer.Download)
}

func discountRoutes(route *routing.Router) {
	see := route.Middleware(policies.Require(access.ViewDiscounts))
	change := route.Middleware(policies.Require(access.ManageDiscounts))

	see.Get("/discounts", discounts.Index)
	change.Post("/discounts", discounts.Store)
	change.Put("/discounts/{discount}", discounts.Update)
	change.Delete("/discounts/{discount}", discounts.Destroy)
}

func reviewRoutes(route *routing.Router) {
	see := route.Middleware(policies.Require(access.ViewReviews))
	change := route.Middleware(policies.Require(access.ManageReviews))

	see.Get("/reviews", reviews.Index)
	change.Put("/reviews/{review}", reviews.Update)
	change.Delete("/reviews/{review}", reviews.Destroy)
}

func customerRoutes(route *routing.Router) {
	see := route.Middleware(policies.Require(access.ViewCustomers))
	change := route.Middleware(policies.Require(access.EditCustomers))
	credit := route.Middleware(policies.Require(access.ChangeCredit))

	see.Get("/customers", customers.Index)
	see.Get("/customers/{customer}", customers.Show)
	change.Put("/customers/{customer}", customers.Update)
	credit.Post("/customers/{customer}/credit", customers.StoreCredit)
	change.Put("/customers/{customer}/subscription", customers.UpdateSubscription)
}

func subscriptionRoutes(route *routing.Router) {
	route = route.Middleware(policies.WhileOn("subscriptions"))
	see := route.Middleware(policies.Require(access.ViewSubscriptions))
	change := route.Middleware(policies.Require(access.ManageSubscriptions))

	see.Get("/subscriptions", adminsubscriptions.Index)

	see.Get("/subscription-plans", adminsubscriptions.IndexPlans)
	change.Post("/subscription-plans", adminsubscriptions.StorePlan)
	change.Put("/subscription-plans/{subscription_plan}", adminsubscriptions.UpdatePlan)
	change.Delete("/subscription-plans/{subscription_plan}", adminsubscriptions.DestroyPlan)

	see.Get("/subscriptions/{subscription}", adminsubscriptions.Show)
	change.Post("/subscriptions/{subscription}/skips", adminsubscriptions.StoreSkip)
	change.Post("/subscriptions/{subscription}/pause", adminsubscriptions.StorePause)
	change.Delete("/subscriptions/{subscription}/pause", adminsubscriptions.DestroyPause)
	change.Post("/subscriptions/{subscription}/cancellation", adminsubscriptions.StoreCancellation)
}

func wholesaleRoutes(route *routing.Router) {
	route = route.Middleware(policies.WhileOn("wholesale"))
	see := route.Middleware(policies.Require(access.ViewWholesale))
	change := route.Middleware(policies.Require(access.ManageWholesale))

	see.Get("/wholesale", companies.Index)
	change.Post("/wholesale/accounts", companies.Store)
	see.Get("/wholesale/accounts/{company}", companies.Show)
	change.Put("/wholesale/accounts/{company}", companies.Update)
	change.Delete("/wholesale/accounts/{company}", companies.Destroy)
	change.Post("/wholesale/accounts/{company}/price-list", companies.StorePriceList)
	change.Post("/wholesale/accounts/{company}/people", companies.StorePerson)
	change.Delete("/wholesale/accounts/{company}/people/{customer}", companies.DestroyPerson)
	see.Get("/wholesale/applications", applications.Index)
	change.Put("/wholesale/applications/settings", applications.UpdateSettings)
	see.Get("/wholesale/applications/{company_application}", applications.Show)
	change.Delete("/wholesale/applications/{company_application}", applications.Destroy)
	change.Post("/wholesale/applications/{company_application}/approval", applications.StoreApproval)
	change.Post("/wholesale/applications/{company_application}/rejection", applications.StoreRejection)
	see.Get("/wholesale/price-lists", pricelists.Index)
	change.Post("/wholesale/price-lists", pricelists.Store)
	see.Get("/wholesale/price-lists/{price_list}", pricelists.Show)
	change.Put("/wholesale/price-lists/{price_list}", pricelists.Update)
	change.Delete("/wholesale/price-lists/{price_list}", pricelists.Destroy)
	see.Get("/wholesale/price-lists/{price_list}/products/{product}", pricelists.ShowProduct)
	change.Put("/wholesale/price-lists/{price_list}/products/{product}", pricelists.UpdateProduct).Limits(productLimits)
}

func rewardRoutes(route *routing.Router) {
	route = route.Middleware(policies.WhileOn("rewards"))
	see := route.Middleware(policies.Require(access.ViewRewards))
	use := route.Middleware(policies.Require(access.UseRewards))
	manage := route.Middleware(policies.Require(access.ManageRewards))

	see.Get("/rewards", rewards.Index)
	see.Get("/rewards/customers/{customer}", rewards.Show)
	use.Post("/rewards/customers/{customer}/redemptions", rewards.StoreRedemption)
	use.Delete("/rewards/customers/{customer}/coupons/{coupon}", rewards.DestroyCoupon)
	manage.Post("/rewards/customers/{customer}/adjustments", rewards.StoreAdjustment)
	manage.Put("/rewards/program", rewards.UpdateProgram)
	use.Put("/rewards/customers/{customer}/birthday", rewards.UpdateBirthday)
	use.Post("/rewards/customers/{customer}/referral", rewards.StoreReferral)
	manage.Post("/rewards/levels", rewards.StoreLevel)
	manage.Put("/rewards/levels/{level}", rewards.UpdateLevel)
	manage.Delete("/rewards/levels/{level}", rewards.DestroyLevel)
	manage.Post("/rewards", rewards.Store)
	manage.Put("/rewards/{reward}", rewards.Update)
	manage.Delete("/rewards/{reward}", rewards.Destroy)
}

func tradeInRoutes(route *routing.Router) {
	route = route.Middleware(policies.WhileOn("trade_ins"))
	see := route.Middleware(policies.Require(access.ViewTradeIns))
	take := route.Middleware(policies.Require(access.TakeTradeIns))
	manage := route.Middleware(policies.Require(access.ManageTradeIns))
	buy := route.Middleware(policies.Require(access.ViewTradeIns, access.ManageSingles, access.ViewCosts))

	see.Get("/trade-ins", tradeins.Index)
	take.Get("/trade-ins/create", tradeins.Create)
	take.Post("/trade-ins", tradeins.Store).Limits(tradeInLimits)
	see.Get("/trade-ins/{trade_in}", tradeins.Show)
	take.Put("/trade-ins/{trade_in}", tradeins.Update).Limits(tradeInLimits)
	take.Post("/trade-ins/{trade_in}/decision", tradeins.StoreDecision)
	buy.Post("/trade-ins/{trade_in}/lot", lots.StoreTradeIn)

	manage.Post("/trade-in-rates", tradeins.StoreRate)
	manage.Delete("/trade-in-rates/{trade_in_rate}", tradeins.DestroyRate)
}

func consignmentRoutes(route *routing.Router) {
	route = route.Middleware(policies.WhileOn("consignment"))
	see := route.Middleware(policies.Require(access.ViewConsignment))
	take := route.Middleware(policies.Require(access.TakeConsignment))
	manage := route.Middleware(policies.Require(access.ManageConsignment))

	see.Get("/consignments", consignment.Index)
	take.Get("/consignments/create", consignment.Create)
	take.Post("/consignments", consignment.Store).Limits(tradeInLimits)
	see.Get("/consignments/{consignment}", consignment.Show)
	take.Put("/consignments/{consignment}", consignment.Update)

	take.Post("/consignment-items/{item}/returns", consignment.StoreReturn)
	take.Post("/consignment-items/{item}/sales", consignment.StoreSale)
	manage.Put("/consignment-items/{item}", consignment.UpdateItem)

	manage.Get("/consignors", consignment.IndexOwners)
	manage.Get("/consignors/{customer}", consignment.ShowOwner)
	manage.Post("/consignors/{customer}/payouts", consignment.StorePayout)
	manage.Post("/consignors/{customer}/corrections", consignment.StoreCorrection)
}

// repairRoutes cover repairs, the parts for them, and the guides that staff write.
func repairRoutes(route *routing.Router) {
	route = route.Middleware(policies.WhileOn("repairs"))
	see := route.Middleware(policies.Require(access.ViewRepairs))
	work := route.Middleware(policies.Require(access.WorkOnRepairs))
	manage := route.Middleware(policies.Require(access.ManageRepairs))

	see.Get("/repairs", adminrepairs.Index)
	work.Get("/repairs/create", adminrepairs.Create)
	work.Post("/repairs", adminrepairs.Store).Timeout(time.Minute)
	see.Get("/repairs/{repair}", adminrepairs.Show)
	work.Put("/repairs/{repair}", adminrepairs.Update).Timeout(time.Minute)
	work.Put("/repairs/{repair}/status", adminrepairs.UpdateStatus)
	work.Post("/repairs/{repair}/notes", adminrepairs.StoreNote)
	work.Post("/repairs/{repair}/payments", adminrepairs.StorePayment)

	see.Get("/guides", guides.Index)
	work.Get("/guides/create", guides.Create)
	see.Get("/guides/matches", guides.IndexMatches)
	work.Post("/guides", guides.Store)
	work.Post("/guides/images", products.StoreImage)
	see.Get("/guides/{repair_guide}", guides.Show)
	work.Get("/guides/{repair_guide}/edit", guides.Edit)
	work.Put("/guides/{repair_guide}", guides.Update)
	manage.Delete("/guides/{repair_guide}", guides.Destroy)

	see.Get("/parts", parts.Index)
	see.Get("/parts/orders", parts.IndexOrders)
	work.Get("/parts/orders/create", parts.CreateOrder)
	work.Post("/parts/orders", parts.StoreOrder)
	see.Get("/parts/orders/{part_order}", parts.ShowOrder)
	work.Delete("/parts/orders/{part_order}", parts.DestroyOrder)
	work.Post("/parts/orders/{part_order}/receipts", parts.StoreReceipt)
	manage.Post("/parts", parts.Store)
	manage.Put("/parts/{part}", parts.Update)
	manage.Delete("/parts/{part}", parts.Destroy)

	manage.Post("/suppliers", parts.StoreSupplier)
	manage.Put("/suppliers/{supplier}", parts.UpdateSupplier)
}

func printRoutes(route *routing.Router) {
	route = route.Middleware(policies.WhileOn("prints"))
	see := route.Middleware(policies.Require(access.ViewPrints))
	work := route.Middleware(policies.Require(access.WorkOnPrints))
	order := route.Middleware(policies.Require(access.ViewOrders, access.WorkOnPrints))
	manage := route.Middleware(policies.Require(access.ManagePrints))

	see.Get("/prints", prints.Index)

	order.Post("/orders/{order}/prints", prints.Store)

	work.Post("/prints/{print_job}/retries", prints.StoreRetry)
	work.Delete("/prints/{print_job}", prints.Destroy)

	manage.Get("/print-files", prints.IndexFiles)
	manage.Post("/print-files", prints.StoreFile)
	manage.Post("/print-files/matches", prints.StoreMatches)
	manage.Get("/print-files/library", prints.IndexLibrary)
	manage.Get("/print-files/library/{file}", prints.ShowLibraryFile)
	manage.Put("/print-files/{print_file}", prints.UpdateFile)
	manage.Delete("/print-files/{print_file}", prints.DestroyFile)
}

func eventRoutes(route *routing.Router) {
	route = route.Middleware(policies.WhileOn("events"))
	see := route.Middleware(policies.Require(access.ViewEvents))
	work := route.Middleware(policies.Require(access.WorkOnEvents))
	manage := route.Middleware(policies.Require(access.ManageEvents))
	write := route.Middleware(policies.Require(access.ManageWebsite))
	setUp := route.Middleware(policies.Require(access.ManageModules))

	see.Get("/events", adminevents.Index)
	see.Get("/events/dates/{date}", adminevents.Show)
	work.Post("/events/dates/{date}/bookings", adminevents.StoreBooking)

	work.Get("/check-in/worker.js", adminevents.ShowWorker)
	work.Get("/check-in/{date}", adminevents.CheckIn)
	work.Post("/check-in/{date}/scans", adminevents.StoreScans)

	manage.Put("/events/dates/{date}", adminevents.Update)
	manage.Post("/events/dates/{date}/cancellation", adminevents.StoreCancellation)
	manage.Delete("/events/dates/{date}/cancellation", adminevents.DestroyCancellation)

	write.Post("/website/articles/{article}/dates", adminevents.Store)

	manage.Delete("/events/bookings/{booking}", adminevents.DestroyBooking)
	manage.Delete("/events/bookings/{booking}/tickets/{ticket}", adminevents.DestroyTicket)
	setUp.Get("/events/wallets", adminevents.EditWallets)
	setUp.Get("/events/wallets/apple/request", adminevents.ShowAppleRequest)
	setUp.Post("/events/wallets/apple", adminevents.UpdateApple)
	setUp.Delete("/events/wallets/apple", adminevents.DestroyApple)
	setUp.Post("/events/wallets/google", adminevents.UpdateGoogle)
	setUp.Delete("/events/wallets/google", adminevents.DestroyGoogle)
}

func marketingRoutes(route *routing.Router) {
	see := route.Middleware(policies.Require(access.ViewMarketing))
	change := route.Middleware(policies.Require(access.ManageMarketing))
	connect := route.Middleware(policies.Require(access.ManageModules))

	see.Get("/marketing", marketing.Index)
	see.Get("/marketing/settings", marketingsettings.Edit)
	change.Put("/marketing/settings", marketingsettings.Update)
	see.Get("/marketing/flows/{flow}", flows.Show)
	change.Put("/marketing/flows/{flow}", flows.Update)
	change.Post("/marketing/flows/{flow}/steps", flows.StoreStep)
	change.Put("/marketing/steps/{step}", flows.UpdateStep)
	change.Delete("/marketing/steps/{step}", flows.DestroyStep)
	see.Get("/marketing/steps/{step}/preview", flows.ShowPreview)
	change.Post("/marketing/steps/{step}/tests", flows.StoreTest)
	change.Get("/marketing/products", campaigns.IndexProducts)
	see.Get("/marketing/campaigns", campaigns.Index)
	change.Get("/marketing/campaigns/create", campaigns.Create)
	change.Get("/marketing/templates/{template}", campaigntemplates.Show)
	change.Post("/marketing/templates/{template}/campaigns", campaigntemplates.Store)
	change.Post("/marketing/campaigns", campaigns.Store)
	change.Post("/marketing/previews", campaigns.StorePreview)
	see.Get("/marketing/campaigns/{campaign}", campaigns.Show)
	change.Put("/marketing/campaigns/{campaign}", campaigns.Update)
	change.Delete("/marketing/campaigns/{campaign}", campaigns.Destroy)
	see.Get("/marketing/campaigns/{campaign}/preview", campaigns.ShowPreview)
	change.Post("/marketing/campaigns/{campaign}/copies", campaigns.StoreCopy)
	change.Post("/marketing/campaigns/{campaign}/tests", campaigns.StoreTest)
	change.Post("/marketing/campaigns/{campaign}/schedule", campaigns.StoreSchedule)
	change.Delete("/marketing/campaigns/{campaign}/schedule", campaigns.DestroySchedule)
	see.Get("/marketing/segments", segments.Index)
	change.Post("/marketing/segments", segments.Store)
	change.Post("/marketing/segments/counts", segments.StoreCount)
	change.Put("/marketing/segments/{segment}", segments.Update)
	change.Delete("/marketing/segments/{segment}", segments.Destroy)
	see.Get("/marketing/texts", texts.Index)
	change.Put("/marketing/texts/settings", texts.UpdateSettings)
	change.Post("/marketing/texts/stops", texts.StoreStop)
	change.Post("/marketing/texts/campaigns", texts.StoreCampaign)
	change.Put("/marketing/texts/campaigns/{campaign}", texts.UpdateCampaign)
	change.Delete("/marketing/texts/campaigns/{campaign}", texts.DestroyCampaign)
	change.Post("/marketing/texts/campaigns/{campaign}/schedule", texts.StoreSchedule)
	change.Delete("/marketing/texts/campaigns/{campaign}/schedule", texts.DestroySchedule)
	see.Get("/marketing/social", social.Index)
	change.Get("/marketing/social/products/{product}", social.ShowProduct)
	change.Get("/marketing/social/posts/create", social.Create)
	change.Post("/marketing/social/posts", social.Store)
	see.Get("/marketing/social/posts/{post}", social.Show)
	change.Put("/marketing/social/posts/{post}", social.Update)
	change.Delete("/marketing/social/posts/{post}", social.Destroy)
	change.Post("/marketing/social/posts/{post}/copies", social.StoreCopy)
	change.Delete("/marketing/social/posts/{post}/schedule", social.DestroySchedule)
	change.Post("/marketing/social/posts/{post}/retries", social.StoreRetry)
	connect.Get("/marketing/social/accounts/create", social.CreateAccount)
	connect.Post("/marketing/social/accounts", social.StoreAccount)
	connect.Get("/marketing/social/accounts/{account}", social.EditAccount)
	connect.Put("/marketing/social/accounts/{account}", social.UpdateAccount)
	connect.Delete("/marketing/social/accounts/{account}", social.DestroyAccount)
	connect.Get("/marketing/social/accounts/{account}/sign-in", social.CreateSignIn)
	connect.Get("/marketing/social/authorized", social.StoreSignIn)
}

func websiteRoutes(route *routing.Router) {
	write := route.Middleware(policies.Require(access.ManageWebsite))
	announce := route.Middleware(policies.Require(access.ManageWebsite, access.ManageMarketing))

	write.Get("/website", articles.Index)
	write.Get("/website/articles/create", articles.Create)
	write.Post("/website/articles", articles.Store)
	write.Get("/website/articles/{article}", articles.Show)
	write.Put("/website/articles/{article}", articles.Update)
	write.Delete("/website/articles/{article}", articles.Destroy)
	write.Delete("/website/articles/{article}/publication", articles.DestroyPublication)
	announce.Post("/website/articles/{article}/campaigns", articles.StoreCampaign)
	announce.Post("/website/articles/{article}/social-posts", articles.StoreSocialPost)

	write.Get("/website/branding", branding.Edit)
	write.Put("/website/branding", branding.Update)
	write.Post("/website/branding/files", brandfiles.Store)
	write.Get("/website/emails", emaildesigns.Edit)
	write.Put("/website/emails", emaildesigns.Update)
	write.Post("/website/emails/previews", emaildesigns.StorePreview)
	write.Post("/website/emails/tests", emaildesigns.StoreTest).Middleware(middleware.ThrottlePerMinute(10).WithBucket("email-test"))
	write.Get("/website/settings", websitesettings.Edit)
	write.Put("/website/settings", websitesettings.Update)

	write.Get("/redirects", redirects.Index)
	write.Post("/redirects", redirects.Store)
	write.Post("/redirects/usual", redirects.StoreUsual)
	write.Put("/redirects/{redirect}", redirects.Update)
	write.Delete("/redirects/{redirect}", redirects.Destroy)
}

func syncRoutes(route *routing.Router) {
	see := route.Middleware(policies.Require(access.ViewSync))
	follow := route.Middleware(policies.Require(access.FollowSync))
	setUp := route.Middleware(policies.Require(access.SetUpSync))

	see.Get("/sync", syncs.Index)
	see.Get("/sync/products", syncs.IndexProducts)
	see.Get("/sync/products/{product}", syncs.ShowProduct)
	follow.Put("/sync/products/{product}", syncs.UpdateProduct)
	follow.Post("/sync/products/{product}/retries", syncs.StoreRetry)
	see.Get("/sync/selling", syncs.IndexSelling)
	follow.Post("/sync/selling", syncs.StoreSelling)
	see.Get("/sync/matches", syncs.IndexMatches)
	follow.Post("/sync/matches", syncs.StoreMatch)
	see.Get("/sync/matches/shared", syncs.IndexShared)
	follow.Post("/sync/matches/shared", syncs.StoreShared)
	follow.Post("/sync/matches/separate", syncs.StoreSeparate)
	follow.Post("/sync/matches/suggested", syncs.StoreSuggested)
	follow.Post("/sync/matches/distinct", syncs.StoreDistinct)
	see.Get("/sync/comparison", syncs.IndexComparison)
	see.Get("/sync/jobs", syncs.IndexJobs)
	see.Get("/sync/jobs/{job}", syncs.ShowJob)
	follow.Post("/sync/connections/{connection}/reads", syncs.StoreRead)
	setUp.Get("/sync/connections/create", syncs.CreateConnection)
	setUp.Post("/sync/connections", syncs.StoreConnection)
	setUp.Get("/sync/connections/{connection}", syncs.EditConnection)
	setUp.Put("/sync/connections/{connection}", syncs.UpdateConnection)
	setUp.Delete("/sync/connections/{connection}", syncs.DestroyConnection)
	setUp.Put("/sync/connections/{connection}/switches", syncs.UpdateSwitches)
	setUp.Put("/sync/connections/{connection}/additions", syncs.UpdateAdditions)
	setUp.Post("/sync/connections/{connection}/additions/counts", syncs.StoreAdditionCount)
	setUp.Get("/sync/connections/{connection}/channels", syncs.IndexChannels)
	setUp.Post("/sync/connections/{connection}/approvals", syncs.StoreApproval)
	setUp.Put("/sync/connections/{connection}/places", syncs.UpdatePlaces)
	setUp.Get("/sync/connections/{connection}/sign-in", syncs.CreateSignIn)
	setUp.Get("/sync/authorized", syncs.StoreSignIn)
	setUp.Get("/sync/rules", syncs.EditRules)
	setUp.Put("/sync/rules", syncs.UpdateRules)
}

func setupRoutes(route *routing.Router) {
	running := route.Middleware(policies.Require(access.ManageSettings))
	importing := route.Middleware(policies.Require(access.RunImports))
	switching := route.Middleware(policies.Require(access.ManageModules))
	emailing := route.Middleware(policies.Require(access.ManageEmail))
	publishing := route.Middleware(policies.Require(access.PublishSite))
	storing := route.Middleware(policies.Require(access.ManageStores))
	staffing := route.Middleware(policies.Require(access.ManageStaff))
	connecting := route.Middleware(policies.Require(access.ManageAPI))
	watching := route.Middleware(policies.Require(access.ViewMonitor))
	updating := route.Middleware(policies.Require(access.ManageSystem))

	settingUp := route.Middleware(policies.RequireAny(readiness.Permissions()...))
	settingUp.Get("/setup", setup.Index)
	settingUp.Get("/setup/{step}", setup.Show)
	settingUp.Put("/setup/{step}/waiver", setup.StoreWaiver)
	settingUp.Delete("/setup/{step}/waiver", setup.DestroyWaiver)
	switching.Post("/setup/kinds", setup.StoreKinds)

	importing.Get("/import", imports.Index)
	importing.Post("/import", imports.Store).Limits(web.Limits{Uploads: 64 << 20}).Timeout(15 * time.Minute)
	importing.Post("/import/woocommerce", imports.StoreWooCommerce)
	importing.Post("/import/collections", imports.StoreCollections).Timeout(15 * time.Minute)

	running.Get("/settings", settings.Index)
	running.Get("/settings/taxes", taxes.Edit)
	running.Put("/settings/taxes", taxes.Update)
	running.Get("/settings/locations", locations.Index)
	running.Post("/settings/locations", locations.Store)
	running.Put("/settings/locations/{location}", locations.Update)
	running.Delete("/settings/locations/{location}", locations.Destroy)
	running.Post("/settings/boxes", settings.SaveBox)
	running.Put("/settings/boxes/{box}", settings.SaveBox)
	running.Delete("/settings/boxes/{box}", settings.DestroyBox)
	running.Post("/settings/shipping-rates", settings.SaveShippingRate)
	running.Put("/settings/shipping-rates/{shipping_rate}", settings.SaveShippingRate)
	running.Delete("/settings/shipping-rates/{shipping_rate}", settings.DestroyShippingRate)
	running.Post("/settings/tax-rates", settings.SaveTaxRate)
	running.Put("/settings/tax-rates/{tax_rate}", settings.SaveTaxRate)
	running.Delete("/settings/tax-rates/{tax_rate}", settings.DestroyTaxRate)

	switching.Get("/modules", modules.Index)
	switching.Put("/modules/{module}", modules.Update)
	switching.Post("/modules/industries/{industry}", modules.StoreIndustry)

	emailing.Get("/email", email.Show)
	emailing.Put("/email", email.Update)
	emailing.Delete("/email", email.Destroy)
	emailing.Put("/email/marketing", marketingaccounts.Update)
	emailing.Put("/email/webhook", emailwebhooks.Update)
	emailing.Post("/email/tests", emailtests.Store).Middleware(middleware.ThrottlePerMinute(10).WithBucket("email-test"))

	watching.Get("/monitor", monitor.Show)

	updating.Get("/updates", updates.Show)
	updating.Post("/updates", updates.Store)
	updating.Put("/updates", updates.Update)
	updating.Get("/updates/progress", updates.ShowProgress)
	updating.Post("/updates/looks", updates.StoreLook)

	updating.Get("/backups", adminbackups.Index)
	updating.Post("/backups", adminbackups.Store)
	updating.Put("/backups/plan", adminbackupplans.Update)
	updating.Get("/backups/key", adminbackupkeys.Show)
	updating.Put("/backups/key", adminbackupkeys.Update)
	updating.Post("/backups/places", adminbackupplaces.Store).Timeout(3 * time.Minute)
	updating.Put("/backups/places/{place}", adminbackupplaces.Update).Timeout(3 * time.Minute)
	updating.Delete("/backups/places/{place}", adminbackupplaces.Destroy)

	switching.Get("/storage", storage.Show)
	switching.Put("/storage", storage.Update).Timeout(3 * time.Minute)
	switching.Post("/storage/moves", filemoves.Store)

	storing.Get("/stores", stores.Index)
	storing.Post("/stores", stores.Store)
	storing.Put("/stores/{store}", stores.Update)
	storing.Delete("/stores/{store}", stores.Destroy)

	updating.Get("/pause", pauses.Show)
	updating.Delete("/pause", pauses.Destroy)

	staffing.Get("/staff", staff.Index)
	staffing.Get("/staff/roles", roles.Index)
	staffing.Post("/staff/roles", roles.Store)
	staffing.Get("/staff/roles/create", roles.Create)
	staffing.Get("/staff/roles/{role}", roles.Edit)
	staffing.Put("/staff/roles/{role}", roles.Update)
	staffing.Delete("/staff/roles/{role}", roles.Destroy)
	staffing.Post("/staff", staff.Store)
	staffing.Put("/staff/second-step", staff.UpdateSecondStep)
	staffing.Put("/staff/{user}", staff.Update)
	staffing.Delete("/staff/{user}", staff.Destroy)
	staffing.Post("/staff/{user}/invitations", staff.StoreInvitation)
	staffing.Post("/staff/{user}/second-step-resets", staff.StoreSecondStepReset)

	connecting.Get("/integrations", integrations.Index)
	connecting.Post("/integrations/keys", integrations.StoreKey)
	connecting.Delete("/integrations/keys/{key}", integrations.DestroyKey)
	connecting.Post("/integrations/endpoints", integrations.StoreEndpoint)
	connecting.Delete("/integrations/endpoints/{endpoint}", integrations.DestroyEndpoint)
	connecting.Post("/integrations/deliveries/{delivery}/retry", integrations.Retry)

	assisting := route.Middleware(policies.Require(access.ConnectAssistants))
	assisting.Get("/assistants", assistants.Index)
	assisting.Post("/assistants", assistants.Store)
	assisting.Delete("/assistants/{connection}", assistants.Destroy)
	assisting.Get("/assistants/authorize", assistants.CreateAuthorization)
	assisting.Post("/assistants/authorize", assistants.StoreAuthorization)

	publishing.Get("/site", sites.Index)
	publishing.Post("/site", sites.Store).Limits(web.Limits{Uploads: sites.UploadLimit}).Timeout(10 * time.Minute)
	publishing.Post("/site/releases/{release}/activate", sites.Activate)
	publishing.Delete("/site", sites.Deactivate)
}
