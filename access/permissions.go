package access

import "github.com/hudsonville-digital-foundry/slate-commerce/models"

// Permission is one thing that staff may do. Roles in the database name them, so
// an ID never changes.
type Permission string

const (
	ViewSales     Permission = "sales.view"
	ViewCosts     Permission = "costs.view"
	ViewReports   Permission = "reports.view"
	ManageReports Permission = "reports.manage"

	ViewOrders   Permission = "orders.view"
	SendOrders   Permission = "orders.send"
	CreateOrders Permission = "orders.create"
	RefundOrders Permission = "orders.refund"

	ViewProducts    Permission = "products.view"
	EditProducts    Permission = "products.edit"
	ViewInventory   Permission = "inventory.view"
	CountInventory  Permission = "inventory.count"
	ViewSingles     Permission = "singles.view"
	ManageSingles   Permission = "singles.manage"
	ViewDiscounts   Permission = "discounts.view"
	ManageDiscounts Permission = "discounts.manage"
	ViewReviews     Permission = "reviews.view"
	ManageReviews   Permission = "reviews.manage"

	ViewCustomers       Permission = "customers.view"
	EditCustomers       Permission = "customers.edit"
	ChangeCredit        Permission = "credit.change"
	ViewSubscriptions   Permission = "subscriptions.view"
	ManageSubscriptions Permission = "subscriptions.manage"
	ViewWholesale       Permission = "wholesale.view"
	ManageWholesale     Permission = "wholesale.manage"
	ViewRewards         Permission = "rewards.view"
	UseRewards          Permission = "rewards.use"
	ManageRewards       Permission = "rewards.manage"

	ViewTradeIns      Permission = "tradeins.view"
	TakeTradeIns      Permission = "tradeins.take"
	ManageTradeIns    Permission = "tradeins.manage"
	ViewConsignment   Permission = "consignment.view"
	TakeConsignment   Permission = "consignment.take"
	ManageConsignment Permission = "consignment.manage"
	ViewRepairs       Permission = "repairs.view"
	WorkOnRepairs     Permission = "repairs.work"
	ManageRepairs     Permission = "repairs.manage"
	ViewPrints        Permission = "prints.view"
	WorkOnPrints      Permission = "prints.work"
	ManagePrints      Permission = "prints.manage"
	ViewEvents        Permission = "events.view"
	WorkOnEvents      Permission = "events.work"
	ManageEvents      Permission = "events.manage"

	ViewMarketing   Permission = "marketing.view"
	ManageMarketing Permission = "marketing.manage"
	ManageWebsite   Permission = "website.manage"

	ManageSettings    Permission = "settings.manage"
	RunImports        Permission = "imports.run"
	ViewSync          Permission = "sync.view"
	FollowSync        Permission = "sync.follow"
	SetUpSync         Permission = "sync.setup"
	ManageModules     Permission = "modules.manage"
	ManageEmail       Permission = "email.manage"
	PublishSite       Permission = "site.publish"
	ManageAPI         Permission = "api.manage"
	ConnectAssistants Permission = "assistants.connect"
	ManageStores      Permission = "stores.manage"
	ManageStaff       Permission = "staff.manage"
	ViewMonitor       Permission = "monitor.view"
	ManageSystem      Permission = "system.manage"
)

// Info describes a permission to whoever puts a role together.
type Info struct {
	ID   Permission `json:"id"`
	Name string     `json:"name"`
	Help string     `json:"help"`
	// Needs are the permissions that this one is no use without. A role that has
	// it always has those too.
	Needs []Permission `json:"needs"`
	// Desk is the pages that have to be in the admin for it to matter, or empty.
	Desk string `json:"desk"`
	// EveryStore says that it is about all stores at once, so someone who only
	// works on some of them never has it.
	EveryStore bool `json:"every_store"`

	// least is the built-in role with the fewest permissions that has it.
	least string
}

type Group struct {
	Name        string `json:"name"`
	Permissions []Info `json:"permissions"`
}

const (
	everyone = models.RoleFulfillment
	managers = models.RoleManager
	owners   = models.RoleOwner
)

func needs(permissions ...Permission) []Permission { return permissions }

// Groups lists every permission in the order that staff see them. The least of
// the built-in roles that has one gets it in an update too, and roles that people
// made don't until someone ticks it.
var Groups = []Group{
	{"Numbers", []Info{
		{ID: ViewSales, Name: "See sales figures", Help: "What you sold in total, on Home and in reports.", least: everyone},
		{ID: ViewCosts, Name: "See costs and profit", Help: "What you paid for your products or a lot of cards, and what you make on them.", least: managers},
		{ID: ViewReports, Name: "See reports", Help: "Open reports, and build dashboards of their own. They only show what this role can see.", least: everyone},
		{ID: ManageReports, Name: "Share and email reports", Needs: needs(ViewReports), least: managers},
	}},
	{"Orders", []Info{
		{ID: ViewOrders, Name: "See orders", least: everyone},
		{ID: SendOrders, Name: "Send orders", Help: "Pack them, buy shipping labels, and leave notes.", Needs: needs(ViewOrders), least: everyone},
		{ID: CreateOrders, Name: "Enter orders", Help: "Write up an order for a customer, record payments, and send reminders.", Needs: needs(ViewOrders), least: managers},
		{ID: RefundOrders, Name: "Refund and cancel orders", Needs: needs(ViewOrders), least: managers},
	}},
	{"Products and stock", []Info{
		{ID: ViewProducts, Name: "See products and collections", least: managers},
		{ID: EditProducts, Name: "Change products and collections", Help: "That includes prices, and listings on eBay and Etsy.", Needs: needs(ViewProducts), least: managers},
		{ID: ViewInventory, Name: "See stock", least: everyone},
		{ID: CountInventory, Name: "Count and correct stock", Needs: needs(ViewInventory), least: everyone},
		{ID: ViewSingles, Name: "See singles", Desk: "singles", least: managers},
		{ID: ManageSingles, Name: "Buy and price singles", Needs: needs(ViewSingles), Desk: "singles", least: managers},
		{ID: ViewDiscounts, Name: "See discounts", least: managers},
		{ID: ManageDiscounts, Name: "Change discounts", Needs: needs(ViewDiscounts), least: managers},
		{ID: ViewReviews, Name: "See reviews", least: managers},
		{ID: ManageReviews, Name: "Publish and remove reviews", Needs: needs(ViewReviews), least: managers},
	}},
	{"Customers", []Info{
		{ID: ViewCustomers, Name: "See customers", Help: "The whole list. People who take repairs or trade-ins can look someone up without this.", least: managers},
		{ID: EditCustomers, Name: "Change customers", Needs: needs(ViewCustomers), least: managers},
		{ID: ChangeCredit, Name: "Change store credit", Needs: needs(ViewCustomers), least: managers},
		{ID: ViewSubscriptions, Name: "See subscriptions", Desk: "subscriptions", least: managers},
		{ID: ManageSubscriptions, Name: "Change subscriptions and plans", Needs: needs(ViewSubscriptions), Desk: "subscriptions", least: managers},
		{ID: ViewWholesale, Name: "See wholesale accounts and prices", Desk: "wholesale", least: managers},
		{ID: ManageWholesale, Name: "Change wholesale accounts and prices", Needs: needs(ViewWholesale), Desk: "wholesale", least: managers},
		{ID: ViewRewards, Name: "See rewards", Desk: "rewards", least: everyone},
		{ID: UseRewards, Name: "Redeem rewards", Help: "Also fill in birthdays and who referred someone.", Needs: needs(ViewRewards), Desk: "rewards", least: everyone},
		{ID: ManageRewards, Name: "Set up rewards", Help: "Choose how customers earn points, and correct someone's points.", Needs: needs(ViewRewards), Desk: "rewards", least: managers},
	}},
	{"At the counter", []Info{
		{ID: ViewTradeIns, Name: "See trade-ins", Desk: "trade_ins", least: everyone},
		{ID: TakeTradeIns, Name: "Take trade-ins", Needs: needs(ViewTradeIns), Desk: "trade_ins", least: everyone},
		{ID: ManageTradeIns, Name: "Set trade-in rates", Needs: needs(ViewTradeIns), Desk: "trade_ins", least: managers},
		{ID: ViewConsignment, Name: "See consigned items", Desk: "consignment", least: everyone},
		{ID: TakeConsignment, Name: "Take in, sell, and return consigned items", Needs: needs(ViewConsignment), Desk: "consignment", least: everyone},
		{ID: ManageConsignment, Name: "Pay consignment owners", Help: "Also change what part of the price they get.", Needs: needs(ViewConsignment), Desk: "consignment", least: managers},
		{ID: ViewRepairs, Name: "See repairs, parts, and repair guides", Desk: "repairs", least: everyone},
		{ID: WorkOnRepairs, Name: "Work on repairs", Help: "Take them in, record payments, order parts, and write repair guides.", Needs: needs(ViewRepairs), Desk: "repairs", least: everyone},
		{ID: ManageRepairs, Name: "Manage repairs", Help: "Give money back, add parts and suppliers, and delete repair guides.", Needs: needs(WorkOnRepairs, ViewRepairs), Desk: "repairs", least: managers},
		{ID: ViewPrints, Name: "See prints", Desk: "prints", least: everyone},
		{ID: WorkOnPrints, Name: "Print orders", Needs: needs(ViewPrints), Desk: "prints", least: everyone},
		{ID: ManagePrints, Name: "Choose print files", Needs: needs(ViewPrints), Desk: "prints", least: managers},
		{ID: ViewEvents, Name: "See events and who's coming", Desk: "events", least: everyone},
		{ID: WorkOnEvents, Name: "Book people and check them in", Needs: needs(ViewEvents), Desk: "events", least: everyone},
		{ID: ManageEvents, Name: "Change event dates and cancel bookings", Needs: needs(ViewEvents), Desk: "events", least: managers},
	}},
	{"Marketing and website", []Info{
		{ID: ViewMarketing, Name: "See emails, texts, and social posts", least: managers},
		{ID: ManageMarketing, Name: "Send emails, texts, and social posts", Needs: needs(ViewMarketing), least: managers},
		{ID: ManageWebsite, Name: "Write pages and posts", Help: "Also add events to the website, set up redirects, and choose how the site shows your products.", least: managers},
	}},
	{"Setup", []Info{
		{ID: ManageSettings, Name: "Change delivery, tax, and locations", least: managers},
		{ID: RunImports, Name: "Import products, customers, and orders", least: managers},
		{ID: ViewSync, Name: "See sync", EveryStore: true, least: managers},
		{ID: FollowSync, Name: "Match products and retry sync", Help: "And choose which products each system sells.", Needs: needs(ViewSync), EveryStore: true, least: managers},
		{ID: SetUpSync, Name: "Set up sync", Help: "Connect other systems, and choose which one is right about what.", Needs: needs(ViewSync), EveryStore: true, least: owners},
		{ID: ManageModules, Name: "Switch modules on and off", Help: "That includes how you take payments, connected social accounts, wallet passes, and where your images are kept.", EveryStore: true, least: owners},
		{ID: ManageEmail, Name: "Set up email", Help: "Choose what sends your store's email. Only for people you trust with everything, because links to choose a new password go out this way.", EveryStore: true, least: owners},
		{ID: PublishSite, Name: "Publish the storefront", Help: "Only for people you trust with everything, because the site can share an address with the admin.", least: owners},
		{ID: ManageStores, Name: "Add and change stores", EveryStore: true, least: owners},
		{ID: ManageStaff, Name: "Manage staff and roles", Help: "They can only give someone what they can do themselves.", EveryStore: true, least: owners},
		{ID: ManageAPI, Name: "Manage API keys and webhooks", Help: "Only for people you trust with everything, because webhooks send your orders and customers to other software.", EveryStore: true, least: owners},
		{ID: ConnectAssistants, Name: "Connect AI assistants", Help: "An assistant such as Claude can then see and do what they can. What it looks up goes to the company behind it.", least: owners},
		{ID: ViewMonitor, Name: "See the system monitor", EveryStore: true, least: owners},
		{ID: ManageSystem, Name: "Install updates and set up backups", Help: "Also switch everything on again in a store you restored from a backup.", EveryStore: true, least: owners},
	}},
}
