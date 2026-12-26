package syncing

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// direction says how a field travels between Slate and a connection. The rule
// of the field decides, unless the connection has a direction of its own.
func (e *engine) direction(field connector.Field, connectionID int64) string {
	mode := e.mode(field)
	if mode == models.SyncOff {
		return models.SyncNone
	}

	if own, ok := e.directions[field][connectionID]; ok {
		return own
	}

	switch {
	case mode == models.SyncTwoWays:
		return models.SyncBoth
	case e.isSource(field, connectionID):
		return models.SyncIn
	default:
		return models.SyncOut
	}
}

// reads reports whether changes to a field in a connection count.
func (e *engine) reads(field connector.Field, connectionID int64) bool {
	direction := e.direction(field, connectionID)

	return direction == models.SyncBoth || direction == models.SyncIn
}

// writes reports whether a connection is sent what the others have.
func (e *engine) writes(field connector.Field, connectionID int64) bool {
	direction := e.direction(field, connectionID)

	return e.traits[connectionID].CanWrite(field) && (direction == models.SyncBoth || direction == models.SyncOut)
}

// everyoneCounts reports whether changes to a field count wherever they are
// made.
func (e *engine) everyoneCounts(field connector.Field) bool {
	for id := range e.connections {
		if !e.reads(field, id) {
			return false
		}
	}

	return true
}

// possible turns a direction into what a connection can do with a field.
func (e *engine) possible(field connector.Field, connectionID int64, direction string) string {
	traits := e.traits[connectionID]
	in := traits.CanRead(field) && (direction == models.SyncBoth || direction == models.SyncIn)
	out := traits.CanWrite(field) && (direction == models.SyncBoth || direction == models.SyncOut)

	switch {
	case in && out:
		return models.SyncBoth
	case in:
		return models.SyncIn
	case out:
		return models.SyncOut
	default:
		return models.SyncNone
	}
}

// adjustable reports whether a connection can have directions of its own.
// Marketplaces can't: every sale there has to count, and the rest is up to
// their listings.
func (e *engine) adjustable(connectionID int64) bool { return !e.traits[connectionID].Lists }

// directionsOf lists how a field travels for every connection.
func (e *engine) directionsOf(field connector.Field) map[int64]string {
	directions := map[int64]string{}
	for id := range e.connections {
		if e.adjustable(id) {
			directions[id] = e.possible(field, id, e.direction(field, id))
		}
	}

	return directions
}

// adopt applies a rule to the engine. When it comes with a direction for each
// connection, those decide which mode it is.
func (e *engine) adopt(rule Rule) {
	stored := e.rules[rule.Field]
	stored.Field, stored.Mode, stored.SyncConnectionID = rule.Field, rule.Mode, rule.ConnectionID
	delete(e.directions, rule.Field)

	if rule.Directions != nil {
		stored.Mode = models.SyncTwoWays
		e.rules[rule.Field] = stored
		e.directions[rule.Field] = map[int64]string{}

		alone, used := true, false
		for id := range e.connections {
			if !e.adjustable(id) {
				alone = alone && !e.traits[id].CanRead(rule.Field)

				continue
			}

			direction := e.possible(rule.Field, id, rule.Directions[id])
			e.directions[rule.Field][id] = direction
			used = used || direction != models.SyncNone
			alone = alone && (!e.reads(rule.Field, id) || e.isSource(rule.Field, id))
		}

		if !used {
			stored.Mode, stored.SyncConnectionID = models.SyncOff, nil
		} else if alone {
			stored.Mode = models.SyncOneWay
		}
	}

	if stored.Mode == models.SyncOff {
		stored.SyncConnectionID = nil
	}
	e.rules[rule.Field] = stored

	// A connection that does what the rule says has no direction of its own, so
	// that the rule can change without it...
	own := e.directions[rule.Field]
	delete(e.directions, rule.Field)

	maps.DeleteFunc(own, func(id int64, direction string) bool {
		usual := e.possible(rule.Field, id, e.direction(rule.Field, id))

		return direction == usual || stored.Mode == models.SyncOneWay && e.isSource(rule.Field, id)
	})
	if len(own) > 0 {
		e.directions[rule.Field] = own
	}
}

func (e *engine) saveRule(ctx context.Context, field connector.Field) error {
	rule := e.rules[field]
	if err := models.Save(ctx, rule.ID, &rule); err != nil {
		return err
	}
	e.rules[field] = rule

	if _, err := model.Query[models.SyncDirection]().WhereEq("field", field).Delete(ctx); err != nil {
		return err
	}

	directions := []models.SyncDirection{}
	for _, id := range slices.Sorted(maps.Keys(e.directions[field])) {
		directions = append(directions, models.SyncDirection{SyncConnectionID: id, Field: field, Direction: e.directions[field][id]})
	}

	return model.InsertMany(ctx, directions)
}

// Rules returns the rule of every field, with the direction for each
// connection.
func Rules(ctx context.Context) ([]Rule, error) {
	e, err := load(ctx)
	if err != nil {
		return nil, err
	}

	rules := []Rule{}
	for _, field := range slices.Concat([]connector.Field{connector.Stock}, connector.VariantFields, connector.ProductFields) {
		rules = append(rules, Rule{Field: field, Mode: e.mode(field), ConnectionID: e.rules[field].SyncConnectionID, Directions: e.directionsOf(field)})
	}

	return rules, nil
}

// Advice points out what staff may not have meant by their rules.
type Advice struct {
	Field connector.Field `json:"field"`
	// Warning is false for something that is only good to know.
	Warning bool   `json:"warning"`
	Message string `json:"message"`
}

// Advise looks for rules that work against each other. The changes aren't
// saved, so that staff can see what comes of them first.
func Advise(ctx context.Context, changes []Rule) ([]Advice, error) {
	e, err := load(ctx)
	if err != nil {
		return nil, err
	}

	for _, rule := range changes {
		e.adopt(rule)
	}

	advice := []Advice{}
	for _, field := range slices.Concat([]connector.Field{connector.Stock}, connector.VariantFields, connector.ProductFields) {
		if e.mode(field) != models.SyncOff {
			advice = append(advice, e.advise(field)...)
		}
	}

	return append(advice, e.advisePrices()...), nil
}

var fieldNames = map[connector.Field]string{
	connector.SKU: "SKU", connector.CompareAtPrice: "compare-at price", connector.ProductType: "product type",
}

func (e *engine) advise(field connector.Field) []Advice {
	name := fieldNames[field]
	if name == "" {
		name = string(field)
	}

	var advice []Advice
	say := func(warning bool, format string, args ...any) {
		advice = append(advice, Advice{Field: field, Warning: warning, Message: fmt.Sprintf(format, args...)})
	}

	var from, to, sellers []string
	ids := slices.Sorted(maps.Keys(e.connections))
	for _, id := range ids {
		c := e.connections[id]
		if e.traits[id].CanRead(field) && e.reads(field, id) {
			from = append(from, c.Name)
			if c.Connector != SlateConnector && e.adjustable(id) {
				sellers = append(sellers, c.Name)
			}
		}
		if e.writes(field, id) {
			to = append(to, c.Name)
		}
	}

	if len(from) == 1 && (len(to) == 0 || len(to) == 1 && to[0] == from[0]) && len(e.connections) > 1 {
		say(false, "Nothing gets the %s from %s. Choose where it should go, or don't sync it.", name, from[0])
	}

	for _, id := range ids {
		if !e.adjustable(id) {
			continue
		}

		c := e.connections[id]

		switch direction := e.possible(field, id, e.direction(field, id)); {
		case field == connector.Stock && direction == models.SyncOut:
			say(true, "What sells in %s doesn't come off your stock, and Slate puts the count there back. That's only right if nothing sells there, or while another service copies those sales.", c.Name)
		case field == connector.Stock && direction == models.SyncNone && e.traits[id].CanWrite(field):
			say(true, "%s keeps its own count, so it can sell something you've already sold elsewhere.", c.Name)
		case direction == models.SyncIn && len(from) > 1 && e.traits[id].CanWrite(field):
			if field == connector.Stock {
				say(true, "Sales in %s count everywhere, but %s never hears what sold elsewhere, so it can sell something you don't have anymore.", c.Name, c.Name)
			} else {
				say(true, "%s can change the %s everywhere, but never gets a change from %s. It keeps the old one until someone changes it there too.",
					c.Name, name, either(without(from, c.Name)))
			}
		}
	}

	if field == connector.Stock && len(sellers) > 1 {
		say(false, "Does another service keep stock in step between %s? Turn that off before you use this rule, or Slate counts each sale twice.", both(sellers))
	}

	return advice
}

// advisePrices looks at two fields that only make sense together.
func (e *engine) advisePrices() []Advice {
	if e.mode(connector.Price) == models.SyncOff || e.mode(connector.CompareAtPrice) == models.SyncOff {
		return nil
	}

	price, before := value64(e.rules[connector.Price].SyncConnectionID), value64(e.rules[connector.CompareAtPrice].SyncConnectionID)
	// A system without compare-at prices can't be right about them...
	if price == before || before == 0 || !e.traits[price].CanRead(connector.CompareAtPrice) {
		return nil
	}

	return []Advice{{Field: connector.CompareAtPrice, Warning: true, Message: fmt.Sprintf(
		"The price comes from %s, but the compare-at price from %s. A sale that starts in one of them can show the wrong discount.",
		e.connections[price].Name, e.connections[before].Name)}}
}

func without(names []string, name string) []string {
	return slices.DeleteFunc(slices.Clone(names), func(n string) bool { return n == name })
}

func both(names []string) string   { return list(names, "and") }
func either(names []string) string { return list(names, "or") }

func list(names []string, word string) string {
	switch n := len(names); {
	case n < 2:
		return strings.Join(names, "")
	case n == 2:
		return names[0] + " " + word + " " + names[1]
	default:
		return strings.Join(names[:n-1], ", ") + ", " + word + " " + names[n-1]
	}
}

func loadDirections(ctx context.Context) (map[connector.Field]map[int64]string, error) {
	stored, err := model.Query[models.SyncDirection]().Get(ctx)
	if err != nil {
		return nil, err
	}

	directions := map[connector.Field]map[int64]string{}
	for _, d := range stored {
		if directions[d.Field] == nil {
			directions[d.Field] = map[int64]string{}
		}
		directions[d.Field][d.SyncConnectionID] = d.Direction
	}

	return directions, nil
}
