package importer

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/singles"
	"github.com/hudsonville-digital-foundry/slate-commerce/card"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	cards "github.com/hudsonville-digital-foundry/slate-commerce/modules/singles"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// singles reads TCGplayer's inventory file, or a file with simpler names for
// the same columns.
func (j *job) singles(ctx context.Context, rows []row) error {
	for _, columns := range [][]string{{"product name", "name"}, {"condition", "grade"}, {"total quantity", "quantity"}} {
		if err := require(rows, columns...); err != nil {
			return err
		}
	}

	location, err := models.Kept[models.Location]().OrderBy("position").OrderBy("id").First(ctx)
	if err != nil {
		return err
	}

	before := j.Created + j.Updated

	for _, r := range rows {
		// TCGplayer lists its whole catalog, most of which a store doesn't have...
		if text := r.get("total quantity", "quantity"); text == "" || text == "0" && r.get("tcgplayer id") != "" {
			continue
		}

		intake, err := j.single(ctx, r)
		if err == nil {
			intake.LocationID = location.ID

			var added singles.Added
			if added, err = singles.Add(ctx, intake); err == nil {
				j.count(added.Created)
			}
		}

		if problem, ok := errors.AsType[*singles.Problem](err); ok {
			err = &rowProblem{r, problem.Message}
		} else if problem, ok := errors.AsType[*catalog.Problem](err); ok {
			err = &rowProblem{r, problem.Message}
		}

		if problem, ok := errors.AsType[*rowProblem](err); ok {
			j.Skipped++
			j.problem(problem.row, "%s", problem.message)
		} else if err != nil {
			return err
		}
	}

	if j.Created+j.Updated == before {
		return nil
	}

	return module.From(ctx).SwitchOn(ctx, cards.ID)
}

func (j *job) single(ctx context.Context, r row) (singles.Intake, error) {
	quantity, err := strconv.ParseInt(r.get("total quantity", "quantity"), 10, 64)
	if err != nil {
		return singles.Intake{}, &rowProblem{r, "the quantity isn't a whole number."}
	}

	copies := singles.Copies{
		Quantity: quantity, Grader: r.get("grader"), Grade: r.get("grade"), CertNumber: r.get("cert number"),
		SKU: r.get("sku"), TCGplayerSKU: r.get("tcgplayer id"),
	}
	language := r.get("language")

	if copies.Grader == "" {
		condition, finish, named := readCondition(r.get("condition"))
		if condition == "" {
			return singles.Intake{}, &rowProblem{r, fmt.Sprintf("%q isn't a condition of a single card.", r.get("condition"))}
		}
		copies.Condition, copies.Finish, language = condition, finish, cmp.Or(language, named)
	}
	copies.Finish = cmp.Or(r.get("finish", "printing"), copies.Finish)

	if text := strings.TrimPrefix(r.get("tcg marketplace price", "price"), "$"); text != "" {
		price, err := money.Parse(text, store.From(ctx).Currency)
		if err != nil {
			return singles.Intake{}, &rowProblem{r, "price: " + err.Error() + "."}
		}
		copies.Price = &price
	}

	game := r.get("product line", "game")
	c := card.Card{
		Source: models.CardFromFile, Game: card.Game{ID: card.GameID(game), Name: game}, SetCode: r.get("set code"), SetName: r.get("set name", "set"),
		Number: strings.TrimPrefix(r.get("number"), "'"), Name: r.get("product name", "name"), Rarity: r.get("rarity"),
		Language: language, ImageURL: r.get("photo url", "image url"),
	}
	c.SourceID = catalog.Handle(strings.Join([]string{c.Game.ID, c.SetName, c.Number, c.Name}, " "))

	return singles.Intake{Card: c, Copies: []singles.Copies{copies}, Key: fmt.Sprintf("import:%d:%d", j.ID, r.line), Source: "import", Counted: true}, nil
}

// readCondition takes apart what TCGplayer writes as one, such as Lightly
// Played Holofoil or Near Mint Foil - Japanese.
func readCondition(text string) (condition, finish, language string) {
	if before, after, ok := strings.Cut(text, " - "); ok && card.LanguageCode(after) != "" {
		text, language = before, after
	}

	if condition = card.ConditionCode(text); condition != "" {
		return condition, card.Normal, language
	}

	for _, c := range card.Conditions {
		if len(text) > len(c.Name) && strings.EqualFold(text[:len(c.Name)], c.Name) && text[len(c.Name)] == ' ' {
			return c.Code, strings.TrimSpace(text[len(c.Name):]), language
		}
	}

	return "", "", language
}
