package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/images"
)

// Bare routes set no cookies, so that a CDN can keep their answers.
func Bare(route *routing.Router, _ *config.Config) {
	route.Get("/storage/products/{file}", images.Show)
}
