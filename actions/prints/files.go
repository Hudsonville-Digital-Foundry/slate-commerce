package prints

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/bambuddy"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// mostPieces keeps typing errors from filling the queue.
const mostPieces = 10_000

// Choice is what staff pick to print a variant with.
type Choice struct {
	VariantID int64 `json:"variant_id"`
	// Service is Bambuddy unless it says otherwise. For Printago, SKU is all there
	// is to choose.
	Service string `json:"service"`
	SKU     string `json:"sku"`
	FileID  int64  `json:"file_id"`
	Plate   int64  `json:"plate"`
	Makes   int64  `json:"makes"`
	Needs   int64  `json:"needs"`
}

// Library finds sliced files by their name.
func Library(ctx context.Context, search string) ([]bambuddy.File, error) {
	client, _, err := connect(ctx)
	if err != nil {
		return nil, err
	}

	files, err := client.Files(ctx)
	if err != nil {
		return nil, unreachable("file_id", err)
	}

	search = strings.ToLower(strings.TrimSpace(search))
	files = slices.DeleteFunc(files, func(f bambuddy.File) bool {
		return !f.Sliced() || !strings.Contains(strings.ToLower(f.Name), search)
	})
	slices.SortFunc(files, func(a, b bambuddy.File) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(b.ID, a.ID))
	})

	return files[:min(len(files), 50)], nil
}

// Plates lists what a file can print.
func Plates(ctx context.Context, fileID int64) ([]bambuddy.Plate, error) {
	client, _, err := connect(ctx)
	if err != nil {
		return nil, err
	}

	plates, err := client.Plates(ctx, fileID)

	return plates, unreachable("file_id", err)
}

// Choose adds a print file to a variant, or changes the one with the ID.
func Choose(ctx context.Context, id int64, c Choice) error {
	c.Service = cmp.Or(c.Service, Bambuddy)
	if c.Service == Printago {
		c.FileID, c.Plate, c.Makes, c.Needs = 0, 0, 1, 1
	}

	switch {
	case c.Makes < 1 || c.Makes > mostPieces:
		return &Problem{"makes", "Enter how many pieces come out of one print."}
	case c.Needs < 1 || c.Needs > mostPieces:
		return &Problem{"needs", "Enter how many of them one product needs."}
	}

	if known, err := models.Kept[models.Variant]().WhereEq("id", c.VariantID).Exists(ctx); err != nil {
		return err
	} else if !known {
		return &Problem{"variant_id", "Choose what this file prints."}
	}

	describe := describeFile
	if c.Service == Printago {
		describe = describeSKU
	}

	file, err := describe(ctx, c)
	if err != nil {
		return err
	}
	file.Service = c.Service
	file.VariantID, file.Makes, file.Needs = c.VariantID, c.Makes, c.Needs

	if id == 0 {
		err = model.Create(ctx, &file)
	} else {
		_, err = model.Query[models.PrintFile]().WhereEq("id", id).Update(ctx, db.Values{
			"variant_id": file.VariantID, "service": file.Service, "file_id": file.FileID, "file_name": file.FileName, "plate": file.Plate, "plate_name": file.PlateName,
			"printer": file.Printer, "makes": file.Makes, "needs": file.Needs,
		})
	}

	if db.IsUniqueViolation(err) && c.Service == Printago {
		return &Problem{"sku", "This product has a SKU in Printago already."}
	}
	if db.IsUniqueViolation(err) {
		return &Problem{"file_id", "This product has this file and plate already."}
	}

	return err
}

// describeFile asks for the names of the file and its plate, so that staff
// recognize them later.
func describeFile(ctx context.Context, c Choice) (models.PrintFile, error) {
	if c.FileID == 0 {
		return models.PrintFile{}, &Problem{"file_id", "Choose a file."}
	}

	client, _, err := connect(ctx)
	if err != nil {
		return models.PrintFile{}, err
	}

	file, err := client.File(ctx, c.FileID)
	if bambuddy.Missing(err) {
		return models.PrintFile{}, &Problem{"file_id", "This file isn't in Bambuddy anymore. Choose another one."}
	}
	if err != nil {
		return models.PrintFile{}, unreachable("file_id", err)
	}
	if !file.Sliced() {
		return models.PrintFile{}, &Problem{"file_id", "This file isn't sliced yet. Slice it first, and upload the sliced file to Bambuddy."}
	}

	found := models.PrintFile{FileID: file.ID, FileName: file.Name, Printer: file.Printer}

	plates, err := client.Plates(ctx, c.FileID)
	if err != nil {
		return models.PrintFile{}, unreachable("file_id", err)
	}
	if len(plates) < 2 {
		return found, nil
	}

	i := slices.IndexFunc(plates, func(p bambuddy.Plate) bool { return p.Index == c.Plate })
	if i < 0 {
		return models.PrintFile{}, &Problem{"plate", "Choose which plate to print."}
	}
	found.Plate, found.PlateName = plates[i].Index, plates[i].Name

	return found, nil
}

// unreachable says why Bambuddy didn't answer next to a field of a form.
func unreachable(field string, err error) error {
	if err == nil {
		return nil
	}

	if refused, ok := errors.AsType[*bambuddy.Error](err); ok {
		return &Problem{field, refused.Message}
	}

	return &Problem{field, Explain(err)}
}
