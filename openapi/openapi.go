// Package openapi serves the descriptions of Slate's APIs.
package openapi

import (
	_ "embed"

	"go.laravel.com/web"
)

//go:embed storefront.yaml
var storefront string

//go:embed admin.yaml
var admin string

func Storefront(*web.Request) *web.Response { return yaml(storefront) }
func Admin(*web.Request) *web.Response      { return yaml(admin) }

func yaml(text string) *web.Response {
	return web.Text(text).WithHeader("Content-Type", "application/yaml")
}
