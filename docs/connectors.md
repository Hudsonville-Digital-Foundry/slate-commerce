# Writing a connector

A connector keeps products and stock in step between Slate and another system, and can copy its orders. Matching, rules, retries, limits on large changes, history, and the admin pages come with the [sync engine](sync.md), so a connector only reads and writes.

A connector is a [module](modules.md) that registers a `connector.Connector`:

```go
func (m Module) Register(app *module.Registrar) error {
	app.Connector(m)

	return nil
}
```

It says which fields the system can read and write (`Traits`), and opens a `connector.Client` that reads products and counts, saves a product, and sets stock.

## The client

| Method | |
| :-- | :-- |
| `Check` | Finds out whether the settings work, and which account they belong to |
| `Locations` | Lists the places that have their own stock |
| `Read` | Passes on what changed since a moment, or everything |
| `Save` | Writes the given fields of one product, and returns it as the system has it afterwards |
| `SetStock` | Writes counts, and answers for each one |

Four more interfaces are optional. Add `Authorizer` if owners have to sign in, `Notifier` if the system can send notifications, `OrderReader` if it has orders to copy, and `Lister` for a marketplace where staff choose what is for sale. Set `Lists` in its `Traits`. Categories, conditions, and item details then get a page in the admin, and the engine lists, ends, and keeps track. With `CardLister`, the marketplace also fills in the details of trading cards.

`modules/slate` is the smallest example, `modules/woocommerce` one that talks to another server, and `modules/ebay` and `modules/etsy` marketplaces. The comments in `connector/connector.go` say what the sync engine expects of each method.
