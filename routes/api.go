package routes

import (
	"time"

	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	converting "github.com/hudsonville-digital-foundry/slate-commerce/actions/videos"
	"github.com/hudsonville-digital-foundry/slate-commerce/apikeys"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/products"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/sites"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/videos"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/adminapi"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/emails"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/payments"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/storefront"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/texts"
	"github.com/hudsonville-digital-foundry/slate-commerce/openapi"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Get("/openapi/storefront.yaml", openapi.Storefront)
	route.Get("/openapi/admin.yaml", openapi.Admin)

	route.Post("/webhooks/payments/{provider}", payments.Webhook)
	route.Post("/webhooks/email/resend", emails.StoreResendWebhook)
	route.Post("/webhooks/email/sendgrid", emails.StoreSendGridWebhook)
	route.Post("/webhooks/texts/{service}", texts.StoreWebhook)

	// Mail apps unsubscribe people with this, without opening a page...
	route.Get("/email/{message}/unsubscribe", emails.RedirectToUnsubscribe)
	route.Post("/email/{message}/unsubscribe", emails.StoreOneClick)

	shop := route.Prefix("/storefront").Middleware(middleware.ThrottlePerMinute(300).WithBucket("storefront"))
	shop.Get("/store", storefront.ShowStore)
	shop.Get("/products", storefront.IndexProducts)
	shop.Get("/products/{product}", storefront.ShowProduct)
	shop.Get("/card-games", storefront.IndexCardGames)
	shop.Get("/collections", storefront.IndexCollections)
	shop.Get("/collections/{collection}", storefront.ShowCollection)
	shop.Get("/posts", storefront.IndexPosts)
	shop.Get("/posts/{article}", storefront.ShowPost)
	shop.Get("/pages", storefront.IndexPages)
	shop.Get("/pages/{article}", storefront.ShowPage)
	shop.Get("/guides", storefront.IndexGuides)
	shop.Get("/guides/{article}", storefront.ShowGuide)
	shop.Get("/events", storefront.IndexEvents)
	shop.Get("/events/{article}", storefront.ShowEvent)
	shop.Post("/carts", storefront.StoreCart)
	shop.Get("/carts/{cart}", storefront.ShowCart)
	shop.Post("/carts/{cart}/items", storefront.AddItem)
	shop.Put("/carts/{cart}/items", storefront.UpdateItem)
	shop.Put("/carts/{cart}/discount", storefront.UpdateDiscount)
	shop.Put("/carts/{cart}/customer", storefront.UpdateCustomer)
	shop.Delete("/carts/{cart}/customer", storefront.DestroyCustomer)
	shop.Put("/carts/{cart}/contact", storefront.UpdateContact)
	// A tax service may charge for every new address...
	shop.Post("/carts/{cart}/quote", storefront.Quote).Middleware(middleware.ThrottlePerMinute(60).WithBucket("quotes"))

	// Each of these can send an email...
	route.Post("/storefront/signups", storefront.StoreSignup).Middleware(middleware.ThrottlePerMinute(5).WithBucket("signups"))

	route.Post("/storefront/wholesale-applications", storefront.StoreApplication).Middleware(middleware.ThrottlePerMinute(5).WithBucket("wholesale-applications"))

	shop.Post("/copy-alerts", storefront.StoreCopyAlert).Middleware(middleware.ThrottlePerMinute(20).WithBucket("stock-alerts"))
	shop.Post("/stock-alerts", storefront.StoreStockAlert).Middleware(middleware.ThrottlePerMinute(20).WithBucket("stock-alerts"))

	shop.Get("/products/{product}/reviews", storefront.IndexReviews)
	shop.Post("/products/{product}/reviews", storefront.StoreReview).Middleware(middleware.ThrottlePerMinute(20).WithBucket("reviews"))

	signIns := shop.Middleware(middleware.ThrottlePerMinute(20).WithBucket("sign-ins"))
	signIns.Post("/account/sign-ins", storefront.StoreSignIn)
	signIns.Post("/account/sessions", storefront.StoreSession)
	shop.Delete("/account/sessions", storefront.DestroySession)
	shop.Get("/account", storefront.ShowAccount)
	shop.Put("/account", storefront.UpdateAccount)
	shop.Post("/account/addresses", storefront.StoreAddress)
	shop.Put("/account/addresses/{address}", storefront.UpdateAddress)
	shop.Delete("/account/addresses/{address}", storefront.DestroyAddress)
	shop.Get("/account/orders", storefront.IndexOrders)
	shop.Get("/account/subscriptions", storefront.IndexSubscriptions)
	shop.Get("/account/repairs", storefront.IndexRepairs)
	shop.Get("/account/trade-ins", storefront.IndexTradeIns)
	shop.Get("/account/consignments", storefront.IndexConsignments)
	shop.Get("/account/tickets", storefront.IndexBookings)
	shop.Get("/account/store-credit", storefront.IndexStoreCredit)
	shop.Get("/account/rewards", storefront.ShowRewards)
	shop.Post("/account/redemptions", storefront.StoreRedemption)
	shop.Delete("/account/coupons/{coupon}", storefront.DestroyCoupon)
	shop.Get("/account/prices", storefront.IndexPrices)
	shop.Put("/account/birthday", storefront.UpdateBirthday)
	signIns.Post("/account/referral", storefront.StoreReferral)
	shop.Get("/account/texts", storefront.ShowTexts)
	shop.Delete("/account/texts", storefront.DestroyTexts)
	// This texts a phone...
	route.Post("/storefront/account/texts", storefront.StoreTexts).Middleware(middleware.ThrottlePerMinute(5).WithBucket("text-invites"))
	shop.Get("/account/code-phone", storefront.ShowCodePhone)
	signIns.Put("/account/code-phone", storefront.UpdateCodePhone)
	shop.Delete("/account/code-phone", storefront.DestroyCodePhone)
	route.Post("/storefront/account/code-phone", storefront.StoreCodePhone).Middleware(middleware.ThrottlePerMinute(5).WithBucket("text-invites"))
	shop.Get("/account/reviews", storefront.IndexOwnReviews)
	shop.Delete("/account/reviews/{review}", storefront.DestroyOwnReview)

	// Sites ask this for every missing page, which mustn't use up what they need to show products...
	route.Get("/storefront/redirects", storefront.ShowRedirect).Middleware(middleware.ThrottlePerMinute(300).WithBucket("storefront-redirects"))

	admin := route.Prefix("/admin").Middleware(middleware.ThrottlePerMinute(600).WithBucket("admin-api"))
	admin.Get("/products", adminapi.IndexProducts).Middleware(apikeys.Require(apikeys.ReadProducts))
	admin.Get("/products/{product}", adminapi.ShowProduct).Middleware(apikeys.Require(apikeys.ReadProducts))
	admin.Post("/products", adminapi.StoreProduct).Middleware(apikeys.Require(apikeys.WriteProducts)).Limits(productLimits)
	admin.Put("/products/{product}", adminapi.UpdateProduct).Middleware(apikeys.Require(apikeys.WriteProducts)).Limits(productLimits)
	admin.Delete("/products/{product}", adminapi.DestroyProduct).Middleware(apikeys.Require(apikeys.WriteProducts))
	admin.Post("/downloads", products.StoreDownload).Middleware(apikeys.Require(apikeys.WriteProducts)).
		Limits(downloadLimits).Timeout(downloadTimeout)
	admin.Post("/videos", videos.Store).Middleware(apikeys.Require(apikeys.WriteProducts)).
		Limits(videoLimits).Timeout(downloadTimeout)
	admin.Get("/videos/{video}", videos.Show).Middleware(apikeys.Require(apikeys.ReadProducts))
	admin.Get("/inventory", adminapi.IndexInventory).Middleware(apikeys.Require(apikeys.ReadInventory))
	admin.Post("/inventory/adjustments", adminapi.StoreAdjustment).Middleware(apikeys.Require(apikeys.WriteInventory))
	admin.Get("/orders", adminapi.IndexOrders).Middleware(apikeys.Require(apikeys.ReadOrders))
	admin.Get("/orders/{order}", adminapi.ShowOrder).Middleware(apikeys.Require(apikeys.ReadOrders))
	admin.Post("/orders/{order}/fulfillments", adminapi.StoreFulfillment).Middleware(apikeys.Require(apikeys.WriteOrders))
	admin.Post("/site/releases", adminapi.StoreRelease).Middleware(apikeys.Require(apikeys.WriteSite)).
		Limits(web.Limits{Uploads: sites.UploadLimit}).Timeout(10 * time.Minute)
}

// productLimits leaves room for products with many variants.
var productLimits = web.Limits{Fields: 20_000}

// downloadLimits leaves room for the form around the largest file.
var downloadLimits = web.Limits{Uploads: catalog.LargestDownload + 1<<20}

var videoLimits = web.Limits{Uploads: converting.Largest + 1<<20}

const downloadTimeout = time.Hour
