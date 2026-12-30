package prints

import (
	"strconv"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/prints"
	"github.com/hudsonville-digital-foundry/slate-commerce/bambuddy"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

type filters struct {
	Search string `json:"search"`
	// ID finds one of them, or everything when it is 0.
	ID int64 `json:"id,omitzero"`
}

func IndexFiles(r *web.Request) *web.Response {
	f, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}

	found, err := model.Query[models.PrintFile]().With("variant.product").
		WhereRaw(`exists (
			select 1 from variants v join products p on p.id = v.product_id
			where v.id = print_files.variant_id and v.deleted_at is null and p.deleted_at is null
				and strpos(lower(p.title || ' ' || v.title || ' ' || v.sku || ' ' || print_files.file_name), lower(?)) > 0)`, strings.TrimSpace(f.Search)).
		When(f.ID != 0, func(q *model.Builder[models.PrintFile]) *model.Builder[models.PrintFile] {
			return q.WhereEq("id", f.ID)
		}).
		OrderByRaw("(select p.title from variants v join products p on p.id = v.product_id where v.id = print_files.variant_id)").
		OrderBy("variant_id").OrderBy("id").Paginate(r, r.Page(50))
	if err != nil {
		return web.Fail(err)
	}

	services, err := prints.Services(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Prints/Files", inertia.Props{"files": found, "filters": f, "services": services})
}

func StoreFile(r *web.Request) *web.Response {
	choice, err := r.JSON[prints.Choice]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, prints.Choose(r, 0, choice), "Print file added.")
}

func UpdateFile(r *web.Request) *web.Response {
	file, err := model.FromRoute[models.PrintFile](r)
	if err != nil {
		return web.Fail(err)
	}

	choice, err := r.JSON[prints.Choice]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, prints.Choose(r, file.ID, choice), "Print file saved.")
}

// DestroyFile stops printing a variant from a file. What is in the queue stays.
func DestroyFile(r *web.Request) *web.Response {
	file, err := model.FromRoute[models.PrintFile](r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, model.Delete(r, &file), "Orders won't print this file anymore.")
}

// StoreMatches chooses the SKUs in Printago that are the same in Slate.
func StoreMatches(r *web.Request) *web.Response {
	matched, err := prints.Match(r)

	message := "Nothing new matches. Slate looks at products that don't count stock and don't have a print file yet."
	switch {
	case matched == 1:
		message = "Added 1 SKU that matches."
	case matched > 1:
		message = "Added " + strconv.Itoa(matched) + " SKUs that match."
	}

	return respond.Saved(r, err, message)
}

type libraryFile struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Printer string `json:"printer"`
	Seconds int64  `json:"seconds"`
}

type named struct {
	Search string `json:"search"`
}

// IndexLibrary finds files in Bambuddy.
func IndexLibrary(r *web.Request) *web.Response {
	f, err := r.Query[named]()
	if err != nil {
		return web.Fail(err)
	}

	found, err := prints.Library(r, f.Search)
	if err != nil {
		return problems.Fail(err)
	}

	files := make([]libraryFile, len(found))
	for i, file := range found {
		files[i] = libraryFile{file.ID, file.Name, file.Printer, file.Seconds}
	}

	return web.JSON(map[string]any{"data": files})
}

// ShowLibraryFile lists the plates of a file in Bambuddy.
func ShowLibraryFile(r *web.Request) *web.Response {
	id, err := r.PathInt("file")
	if err != nil {
		return web.Fail(err)
	}

	plates, err := prints.Plates(r, id)
	if err != nil {
		return problems.Fail(err)
	}

	return web.JSON(map[string]any{"plates": append([]bambuddy.Plate{}, plates...)})
}
