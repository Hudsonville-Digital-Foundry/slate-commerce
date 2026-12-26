// Package guides keeps what the store knows about repairing things.
package guides

import (
	"context"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/articles"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// Problem is something about a guide that has to be corrected.
type Problem struct {
	Field   string
	Message string
}

func (p *Problem) Error() string { return p.Message }

// Guide is what staff write about a repair. Everything but the title and the
// body stays with them, also when the text is on the website.
type Guide struct {
	Title        string `json:"title"`
	Body         string `json:"body"`
	Device       string `json:"device"`
	Fault        string `json:"fault"`
	LaborTitle   string `json:"labor_title"`
	LaborPrice   int64  `json:"labor_price"`
	LaborMinutes int64  `json:"labor_minutes"`
	Note         string `json:"note"`
	Parts        []Part `json:"parts"`
}

type Part struct {
	VariantID int64 `json:"variant_id"`
	Quantity  int64 `json:"quantity"`
}

const (
	mostParts   = 100
	mostUnits   = 10_000
	mostMoney   = 100_000_000_00
	mostMinutes = 60 * 24 * 30
)

func check(ctx context.Context, g Guide) error {
	switch {
	case g.LaborPrice < 0 || g.LaborPrice > mostMoney:
		return &Problem{"labor_price", "Check the price."}
	case g.LaborMinutes < 0 || g.LaborMinutes > mostMinutes:
		return &Problem{"labor_minutes", "Enter how many minutes it takes."}
	case len(g.Parts) > mostParts:
		return &Problem{"parts", "A guide can have up to 100 parts."}
	}

	seen := map[int64]bool{}
	for i, part := range g.Parts {
		field := "parts." + strconv.Itoa(i)

		switch {
		case part.Quantity < 1 || part.Quantity > mostUnits:
			return &Problem{field + ".quantity", "Enter how many it takes."}
		case seen[part.VariantID]:
			return &Problem{field + ".quantity", "This part is on the list twice."}
		}
		seen[part.VariantID] = true

		if known, err := model.Query[models.Variant]().WhereEq("id", part.VariantID).Exists(ctx); err != nil {
			return err
		} else if !known {
			return &Problem{field + ".quantity", "Choose this part again."}
		}
	}

	return nil
}

// Save keeps a guide, and creates it when its ID is zero.
func Save(ctx context.Context, guide *models.RepairGuide, g Guide) error {
	if err := check(ctx, g); err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		// The article is locked, so two people can't mix up the parts...
		article := models.Article{ID: guide.ArticleID, Kind: models.ArticleGuide}
		text, err := website(ctx, guide.ArticleID)
		if err != nil {
			return err
		}

		text.Title, text.Body = g.Title, g.Body
		if err := articles.Save(ctx, &article, text); err != nil {
			return err
		}

		guide.ArticleID = article.ID
		guide.Device, guide.Fault, guide.Note = strings.TrimSpace(g.Device), strings.TrimSpace(g.Fault), strings.TrimSpace(g.Note)
		guide.LaborTitle, guide.LaborPrice, guide.LaborMinutes = strings.TrimSpace(g.LaborTitle), g.LaborPrice, g.LaborMinutes
		if err := models.Save(ctx, guide.ID, guide); err != nil {
			return err
		}

		if _, err := model.Query[models.RepairGuidePart]().WhereEq("repair_guide_id", guide.ID).Delete(ctx); err != nil {
			return err
		}

		for i, part := range g.Parts {
			err := model.Create(ctx, &models.RepairGuidePart{RepairGuideID: guide.ID, VariantID: part.VariantID, Quantity: part.Quantity, Position: i})
			if err != nil {
				return err
			}
		}

		return nil
	})
}

// website is what a guide says for the website alone, such as its picture. It
// locks the article.
func website(ctx context.Context, articleID int64) (articles.Text, error) {
	if articleID == 0 {
		return articles.Text{}, nil
	}

	article, err := model.Query[models.Article]().LockForUpdate().Find(ctx, articleID)
	if err != nil {
		return articles.Text{}, err
	}

	current, err := articles.Current(ctx, article)

	return articles.TextOf(current), err
}

// Delete takes a guide away with its text and its history, and from the
// website when it is there.
func Delete(ctx context.Context, guide models.RepairGuide) error {
	article, err := model.Find[models.Article](ctx, guide.ArticleID)
	if err != nil {
		return err
	}

	return articles.Delete(ctx, article)
}
