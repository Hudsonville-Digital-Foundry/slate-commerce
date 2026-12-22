package sites

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/sites"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// UploadLimit is the largest archive that can be deployed.
const UploadLimit = 256 << 20

func Index(r *web.Request) *web.Response {
	releases, err := model.Query[models.SiteRelease]().OrderByDesc("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Site", inertia.Props{"releases": releases, "url": store.From(r).URL})
}

type form struct {
	Site *web.Upload `json:"site"`
}

func Store(r *web.Request) *web.Response {
	_, err := Receive(r, models.CurrentUser(r).Name)

	return respond.Saved(r, err, "Your site is live.")
}

// Receive deploys the zip archive that a request uploads as "site".
func Receive(r *web.Request, source string) (models.SiteRelease, error) {
	f, err := r.Bind[form]()
	if err != nil {
		return models.SiteRelease{}, err
	}

	if f.Site == nil {
		return models.SiteRelease{}, &sites.Problem{Message: "Choose a zip file of your built site."}
	}

	archive, err := f.Site.Open()
	if err != nil {
		return models.SiteRelease{}, err
	}
	defer archive.Close()

	return sites.DeployZip(r, archive, f.Site.Size, source)
}

func Activate(r *web.Request) *web.Response {
	release, err := model.FromRoute[models.SiteRelease](r, "release")
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, sites.Activate(r, release), "This release is live now.")
}

func Deactivate(r *web.Request) *web.Response {
	return respond.Saved(r, sites.Deactivate(r), "The site is offline.")
}
