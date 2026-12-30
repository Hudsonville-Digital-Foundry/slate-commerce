package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/brand"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/webapp"
)

// Bare routes set no cookies, so that a CDN can keep their answers.
func Bare(route *routing.Router, _ *config.Config) {
	route.Get("/storage/products/{file}", images.Show)
	route.Get("/email-pictures/{file}", images.ShowInMail)
	route.Get("/brand-files/{file}", brand.Show)
	route.Get("/admin/app.webmanifest", webapp.ShowManifest)
	route.Get("/admin/worker.js", webapp.ShowWorker)

	assistantRoutes(route)
}
