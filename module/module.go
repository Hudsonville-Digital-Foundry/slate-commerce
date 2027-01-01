// Package module is the contract between Slate and its modules.
package module

import (
	"context"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"github.com/hudsonville-digital-foundry/slate-commerce/card"
	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/label"
	"github.com/hudsonville-digital-foundry/slate-commerce/network"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/pause"
	"github.com/hudsonville-digital-foundry/slate-commerce/payment"
	"github.com/hudsonville-digital-foundry/slate-commerce/shipping"
	"github.com/hudsonville-digital-foundry/slate-commerce/tax"
	"github.com/hudsonville-digital-foundry/slate-commerce/texting"
)

// Module adds a feature to Slate. Modules are compiled in and listed in
// bootstrap/app.go, then switched on and configured in the admin.
type Module interface {
	Info() Info
	// Register runs at startup, whether or not the module is switched on.
	// Slate only calls what it registers while the module is on, except for
	// routes, which check Enabled themselves.
	Register(app *Registrar) error
}

// Checker is a module that can tell whether its settings work. Slate calls
// Check before it switches the module on or saves new settings.
type Checker interface {
	Check(ctx context.Context, settings Settings) error
}

type Info struct {
	// ID is stored with orders and links. It must never change.
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Settings    []Setting `json:"settings"`
	// Addresses are pages that another system reads, for staff to copy.
	Addresses []Address `json:"addresses"`
	// Industries are the tabs that show the module on the Modules page. Without
	// any, it is a core module.
	Industries []Industry `json:"industries"`
}

type Kind string

const (
	Text   Kind = "text"
	Secret Kind = "secret"
	Toggle Kind = "toggle"
	Select Kind = "select"
)

// Setting is a field on the form that Slate draws for a module.
type Setting struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Help     string   `json:"help"`
	Kind     Kind     `json:"kind"`
	Required bool     `json:"required"`
	Default  string   `json:"default"`
	Options  []string `json:"options"`
	// Address is what staff paste into the other system to get this setting.
	Address *Address `json:"address"`
}

// Address is a page of Slate that another system has to know about.
type Address struct {
	// Label is what the other system calls it.
	Label string `json:"label"`
	// URL is a path. Slate puts the store's address in front before it shows it,
	// and the form replaces {key} with what that setting holds.
	URL string `json:"url"`
}

// Registrar is what a module may add to Slate. It covers only what modules
// use today, so that a framework upgrade changes Slate and not every module.
type Registrar struct {
	app      *laravel.Registrar
	registry *Registry
	outbox   *outbox.Registry
	info     Info
}

// Payment offers a payment provider at checkout.
func (r *Registrar) Payment(provider payment.Provider) {
	r.registry.payments = append(r.registry.payments, offered[payment.Provider]{r.info, provider})
}

// Shipping adds delivery options at checkout, next to the store's flat rates.
func (r *Registrar) Shipping(provider shipping.Provider) {
	r.registry.shipping = append(r.registry.shipping, offered[shipping.Provider]{r.info, provider})
}

// Labels buys shipping labels for orders in the admin.
func (r *Registrar) Labels(provider label.Provider) {
	r.registry.labels = append(r.registry.labels, offered[label.Provider]{r.info, provider})
}

// Tax takes over from the store's fixed tax rates.
func (r *Registrar) Tax(provider tax.Provider) {
	r.registry.taxes = append(r.registry.taxes, offered[tax.Provider]{r.info, provider})
}

// Desk adds pages to the admin while the module is on. The pages are part of
// Slate, under /admin, and modules that do the same work share them.
func (r *Registrar) Desk(name string) {
	r.registry.desks = append(r.registry.desks, offered[string]{r.info, name})
}

// Cards adds a catalog of trading cards for staff to find singles in.
func (r *Registrar) Cards(catalog card.Catalog) {
	r.registry.cards = append(r.registry.cards, offered[card.Catalog]{r.info, catalog})
}

// CardPrices says what trading cards sell for.
func (r *Registrar) CardPrices(pricer card.Pricer) {
	r.registry.pricers = append(r.registry.pricers, offered[card.Pricer]{r.info, pricer})
}

// CardRecognizer tells from a photo which trading card it shows.
func (r *Registrar) CardRecognizer(recognizer card.Recognizer) {
	r.registry.recognizers = append(r.registry.recognizers, offered[card.Recognizer]{r.info, recognizer})
}

// Connector adds a system to sync with. The module's settings are asked for
// each connection, so one module can connect several accounts, and the module
// has no switch of its own.
func (r *Registrar) Connector(c connector.Connector) {
	r.registry.connectors = append(r.registry.connectors, offered[connector.Connector]{r.info, c})
}

// OrderSource says that the module lists orders from another system, with its
// ID as their source, so that staff can filter by it. Connectors don't need it.
func (r *Registrar) OrderSource() {
	r.registry.sources = append(r.registry.sources, r.info.ID)
}

// Network adds a social network to post on. The module's settings are asked for
// each account, so one module can connect several accounts, and the module has
// no switch of its own.
func (r *Registrar) Network(n network.Network) {
	r.registry.networks = append(r.registry.networks, offered[network.Network]{r.info, n})
}

// Texts sends text messages, and hears what people text back.
func (r *Registrar) Texts(provider texting.Provider) {
	r.registry.texts = append(r.registry.texts, offered[texting.Provider]{r.info, provider})
}

// Subscribe handles events published while the module is on. A module may
// subscribe once, for as many topics as it likes.
func (r *Registrar) Subscribe(handle func(ctx context.Context, event outbox.Event) error, topics ...string) {
	id := r.info.ID

	r.outbox.Subscribe(outbox.Subscriber{
		Name:   "module:" + id,
		Topics: topics,
		Active: func(ctx context.Context) (bool, error) { return Enabled(ctx, id) },
		Handle: handle,
	})
}

// Every runs work at an interval while the module is on. Only one process
// runs it at a time.
func (r *Registrar) Every(interval time.Duration, name string, work func(ctx context.Context) error) {
	id := r.info.ID

	r.app.Ticks(pause.Quiet(laravel.Tick{
		Name:   "module:" + id + ":" + name,
		Every:  interval,
		Jitter: interval / 10,
		When:   func(host laravel.Host) bool { return host.IsServer() },
		Run: func(ctx context.Context) error {
			enabled, err := Enabled(ctx, id)
			if err != nil || !enabled {
				return err
			}

			_, err = Exclusively(ctx, id+":"+name, work)

			return err
		},
	})...)
}

// Exclusively runs work unless another process is already running it, and
// reports whether it ran.
func Exclusively(ctx context.Context, name string, work func(ctx context.Context) error) (bool, error) {
	return cache.Lock("module:"+name, 15*time.Minute).Run(ctx, work)
}

// Web adds pages for browsers, with sessions and CSRF protection.
func (r *Registrar) Web(routes func(route *routing.Router)) {
	r.app.Web(func(route *routing.Router, _ *config.Config) { routes(route) })
}

// API adds routes under /api, without sessions, such as for webhooks.
func (r *Registrar) API(routes func(route *routing.Router)) {
	r.app.API(func(route *routing.Router, _ *config.Config) { routes(route) })
}

// Views adds templates that pages show as "<module id>::<name>".
func (r *Registrar) Views(files fs.FS) {
	r.app.Views(r.info.ID, files)
}

type offered[T any] struct {
	info     Info
	provider T
}

// Registry holds what the installed modules registered.
type Registry struct {
	modules  []Module
	payments []offered[payment.Provider]
	shipping []offered[shipping.Provider]
	labels   []offered[label.Provider]
	taxes    []offered[tax.Provider]
	cards    []offered[card.Catalog]
	pricers  []offered[card.Pricer]

	recognizers []offered[card.Recognizer]

	connectors []offered[connector.Connector]
	desks      []offered[string]
	sources    []string
	networks   []offered[network.Network]
	texts      []offered[texting.Provider]
}

func From(ctx context.Context) *Registry {
	return laravel.ServicesOf[*Registry](ctx)
}

func (r *Registry) Modules() []Module { return slices.Clone(r.modules) }

func (r *Registry) Find(id string) (Module, bool) {
	i := slices.IndexFunc(r.modules, func(m Module) bool { return m.Info().ID == id })
	if i < 0 {
		return nil, false
	}

	return r.modules[i], true
}

// PaymentOption is a payment provider that shoppers may choose.
type PaymentOption struct {
	ID       string           `json:"id"`
	Label    string           `json:"label"`
	Provider payment.Provider `json:"-"`
}

// Desks lists the pages in the admin whose modules are switched on.
func (r *Registry) Desks(ctx context.Context) ([]string, error) {
	on, err := enabledModules(ctx)

	desks := []string{}
	for _, offer := range r.desks {
		if on[offer.info.ID] && !slices.Contains(desks, offer.provider) {
			desks = append(desks, offer.provider)
		}
	}

	return desks, err
}

// OrderSources lists the modules that are switched on and bring in orders.
func (r *Registry) OrderSources(ctx context.Context) ([]string, error) {
	on, err := enabledModules(ctx)

	return slices.DeleteFunc(slices.Clone(r.sources), func(id string) bool { return !on[id] }), err
}

// TakesPayments reports whether a module offers a way to pay, also while it's off.
func (r *Registry) TakesPayments(id string) bool {
	_, found := r.Payment(id)

	return found
}

// WorksOutTax reports whether a module can take over from the store's tax rates,
// also while it's off.
func (r *Registry) WorksOutTax(id string) bool {
	return slices.ContainsFunc(r.taxes, func(offer offered[tax.Provider]) bool { return offer.info.ID == id })
}

// Payments lists the payment providers whose modules are switched on.
func (r *Registry) Payments(ctx context.Context) ([]PaymentOption, error) {
	on, err := enabledModules(ctx)

	options := []PaymentOption{}
	for _, offer := range r.payments {
		if on[offer.info.ID] {
			options = append(options, PaymentOption{offer.info.ID, offer.provider.Label(), offer.provider})
		}
	}

	return options, err
}

// TestPayments names the providers at checkout that confirm orders without
// taking money.
func (r *Registry) TestPayments(ctx context.Context) ([]string, error) {
	on, err := enabledModules(ctx)
	if err != nil {
		return nil, err
	}

	names := []string{}
	for _, offer := range r.payments {
		tester, ok := offer.provider.(payment.Tester)
		if !ok || !on[offer.info.ID] {
			continue
		}

		testing, err := tester.TakesNoMoney(ctx)
		if err != nil {
			return nil, err
		}

		if testing {
			names = append(names, offer.info.Name)
		}
	}

	return names, nil
}

// Payment finds a provider even when its module is off, because orders that
// were paid with it can still be refunded.
func (r *Registry) Payment(id string) (payment.Provider, bool) {
	for _, offer := range r.payments {
		if offer.info.ID == id {
			return offer.provider, true
		}
	}

	return nil, false
}

// Shipping lists the shipping providers whose modules are switched on, by
// module ID.
func (r *Registry) Shipping(ctx context.Context) (map[string]shipping.Provider, error) {
	on, err := enabledModules(ctx)

	providers := map[string]shipping.Provider{}
	for _, offer := range r.shipping {
		if on[offer.info.ID] {
			providers[offer.info.ID] = offer.provider
		}
	}

	return providers, err
}

// LabelOption is a module that sells shipping labels.
type LabelOption struct {
	ID       string
	Name     string
	Provider label.Provider
}

// Labels lists the label providers whose modules are switched on.
func (r *Registry) Labels(ctx context.Context) ([]LabelOption, error) {
	on, err := enabledModules(ctx)

	options := []LabelOption{}
	for _, offer := range r.labels {
		if on[offer.info.ID] {
			options = append(options, LabelOption{offer.info.ID, offer.info.Name, offer.provider})
		}
	}

	return options, err
}

// Label finds a provider even when its module is off, because labels that
// were bought with it can still be printed and voided.
func (r *Registry) Label(id string) (LabelOption, bool) {
	for _, offer := range r.labels {
		if offer.info.ID == id {
			return LabelOption{offer.info.ID, offer.info.Name, offer.provider}, true
		}
	}

	return LabelOption{}, false
}

// Tax returns the tax provider that has taken over and its module, or nil.
func (r *Registry) Tax(ctx context.Context) (tax.Provider, Info, error) {
	on, err := enabledModules(ctx)
	if err != nil {
		return nil, Info{}, err
	}

	for _, offer := range r.taxes {
		if on[offer.info.ID] {
			return offer.provider, offer.info, nil
		}
	}

	return nil, Info{}, nil
}

// TaxCodes lists the codes for kinds of goods, or none when the store's tax
// provider has no such codes.
func (r *Registry) TaxCodes(ctx context.Context) ([]tax.Code, error) {
	provider, _, err := r.Tax(ctx)
	if err != nil {
		return nil, err
	}

	if classifier, ok := provider.(tax.Classifier); ok {
		return classifier.Codes(ctx)
	}

	return []tax.Code{}, nil
}

// TestTax names the tax provider when its answers aren't meant for real orders,
// and is empty otherwise.
func (r *Registry) TestTax(ctx context.Context) (string, error) {
	provider, info, err := r.Tax(ctx)
	if err != nil {
		return "", err
	}

	tester, ok := provider.(tax.Tester)
	if !ok {
		return "", nil
	}

	if testing, err := tester.Testing(ctx); err != nil || !testing {
		return "", err
	}

	return info.Name, nil
}

// CardCatalogs lists the card catalogs whose modules are switched on, by module
// ID.
func (r *Registry) CardCatalogs(ctx context.Context) ([]CardCatalog, error) {
	on, err := enabledModules(ctx)

	catalogs := []CardCatalog{}
	for _, offer := range r.cards {
		if on[offer.info.ID] {
			catalogs = append(catalogs, CardCatalog{offer.info.ID, offer.info.Name, offer.provider})
		}
	}

	return catalogs, err
}

// CardCatalog is a module that knows trading cards.
type CardCatalog struct {
	ID       string
	Name     string
	Provider card.Catalog
}

// CardPricer returns the first price source that is switched on, or nil.
func (r *Registry) CardPricer(ctx context.Context) (card.Pricer, error) {
	on, err := enabledModules(ctx)
	if err != nil {
		return nil, err
	}

	for _, offer := range r.pricers {
		if on[offer.info.ID] {
			return offer.provider, nil
		}
	}

	return nil, nil
}

// CardRecognizer returns the first recognizer that is switched on, or nil.
func (r *Registry) CardRecognizer(ctx context.Context) (card.Recognizer, error) {
	on, err := enabledModules(ctx)
	if err != nil {
		return nil, err
	}

	for _, offer := range r.recognizers {
		if on[offer.info.ID] {
			return offer.provider, nil
		}
	}

	return nil, nil
}

// Connector finds what a module added with Registrar.Connector.
func (r *Registry) Connector(id string) (Info, connector.Connector, bool) {
	for _, offer := range r.connectors {
		if offer.info.ID == id {
			return offer.info, offer.provider, true
		}
	}

	return Info{}, nil, false
}

// Connectors lists the modules that can be connected.
func (r *Registry) Connectors() []Info {
	infos := make([]Info, len(r.connectors))
	for i, offer := range r.connectors {
		infos[i] = offer.info
	}

	return infos
}

// Texts returns the service that sends texts, or nil when none is on.
func (r *Registry) Texts(ctx context.Context) (Info, texting.Provider, error) {
	on, err := enabledModules(ctx)

	for _, offer := range r.texts {
		if on[offer.info.ID] {
			return offer.info, offer.provider, err
		}
	}

	return Info{}, nil, err
}

// Texter finds a service even when its module is off, because people who text
// STOP must be heard.
func (r *Registry) Texter(id string) (texting.Provider, bool) {
	for _, offer := range r.texts {
		if offer.info.ID == id {
			return offer.provider, true
		}
	}

	return nil, false
}

// Network finds what a module added with Registrar.Network.
func (r *Registry) Network(id string) (Info, network.Network, bool) {
	for _, offer := range r.networks {
		if offer.info.ID == id {
			return offer.info, offer.provider, true
		}
	}

	return Info{}, nil, false
}

// Networks lists the modules that can post on a social network.
func (r *Registry) Networks() []Info {
	infos := make([]Info, len(r.networks))
	for i, offer := range r.networks {
		infos[i] = offer.info
	}

	return infos
}

// Connects tells whether a module is set up once for each account, instead of
// having a switch of its own.
func (r *Registry) Connects(id string) bool {
	_, _, syncs := r.Connector(id)
	_, _, posts := r.Network(id)

	return syncs || posts
}

// Install registers modules with the application. Laravel runs each package
// type once, so all modules share this one package.
func Install(modules ...Module) laravel.Package {
	return &installer{modules: modules}
}

type installer struct {
	modules []Module
}

var validID = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

func (i *installer) Register(app *laravel.Registrar) error {
	registry, events := laravel.Builder[Registry](app), laravel.Builder[outbox.Registry](app)

	for _, m := range i.modules {
		info := m.Info()

		if !validID.MatchString(info.ID) {
			return fmt.Errorf("module ID %q must be lowercase letters, digits and underscores", info.ID)
		}

		if _, taken := registry.Find(info.ID); taken {
			return fmt.Errorf("two modules are called %q", info.ID)
		}

		registry.modules = append(registry.modules, m)

		if err := m.Register(&Registrar{app: app, registry: registry, outbox: events, info: info}); err != nil {
			return fmt.Errorf("module %s: %w", info.ID, err)
		}
	}

	return nil
}
