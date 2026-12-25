package events

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/wallet"
)

// Wallets are the wallets that a store can put tickets in.
type Wallets struct {
	Apple  bool `json:"apple"`
	Google bool `json:"google"`
}

func walletsOf(a models.WalletAccount) Wallets {
	return Wallets{Apple: a.AppleCertificate != "", Google: a.GoogleIssuer != ""}
}

func account(ctx context.Context, storeID int64) (models.WalletAccount, error) {
	found, err := model.Query[models.WalletAccount]().WhereEq("store_id", storeID).First(ctx)
	if db.IsNotFound(err) {
		return models.WalletAccount{StoreID: storeID}, nil
	}

	return found, err
}

func WalletsFor(ctx context.Context, storeID int64) (Wallets, error) {
	found, err := account(ctx, storeID)

	return walletsOf(found), err
}

// Linked is what staff see about the accounts.
type Linked struct {
	Wallets
	PassType string `json:"pass_type"`
	// AppleExpires is when Apple has to sign a new certificate.
	AppleExpires *time.Time `json:"apple_expires"`
	GoogleIssuer string     `json:"google_issuer"`
	GoogleEmail  string     `json:"google_email"`
}

func LinkedWallets(ctx context.Context, storeID int64) (Linked, error) {
	found, err := account(ctx, storeID)
	if err != nil {
		return Linked{}, err
	}

	linked := Linked{Wallets: walletsOf(found), GoogleIssuer: found.GoogleIssuer}

	// Staff have to see an account that stopped working too, so that they can
	// link it again...
	if linked.Apple {
		if cert, err := wallet.ReadCertificate([]byte(found.AppleCertificate)); err == nil {
			linked.AppleExpires, linked.PassType = &cert.NotAfter, wallet.PassTypeOf(cert)
		}
	}
	if linked.Google {
		if google, err := wallet.OpenGoogle(found.GoogleIssuer, found.GoogleKey.Value); err == nil {
			linked.GoogleEmail = google.Email
		}
	}

	return linked, nil
}

// AppleRequest is the file that a store's owner uploads to Apple. The key
// behind it stays the same, so that a certificate can be renewed with it too.
func AppleRequest(ctx context.Context, shop *store.Store) ([]byte, error) {
	found, err := keep(ctx, shop.ID, func(a *models.WalletAccount) error {
		if a.AppleKey.Value != "" {
			return nil
		}

		key, err := wallet.NewAppleKey()
		a.AppleKey = crypt.NewEncrypted(key)

		return err
	})
	if err != nil {
		return nil, err
	}

	return wallet.AppleRequest(found.AppleKey.Value, shop.Name)
}

// LinkApple keeps the certificate that Apple made for the request.
func LinkApple(ctx context.Context, storeID int64, file []byte) error {
	found, err := account(ctx, storeID)
	if err != nil {
		return err
	}
	if found.AppleKey.Value == "" {
		return &Problem{"certificate", "Download the request first, and make the certificate at Apple with it."}
	}

	certificate, issuer, err := wallet.ConnectApple(ctx, found.AppleKey.Value, file)
	if err != nil {
		return err
	}

	_, err = keep(ctx, storeID, func(a *models.WalletAccount) error {
		a.AppleCertificate, a.AppleIssuer = certificate, issuer

		return nil
	})

	return err
}

// LinkGoogle keeps an account that Google accepts.
func LinkGoogle(ctx context.Context, storeID int64, issuer string, key []byte) error {
	issuer = strings.TrimSpace(issuer)

	google, err := wallet.OpenGoogle(issuer, string(key))
	if err != nil {
		return err
	}
	if err := google.Check(ctx); err != nil {
		return err
	}

	_, err = keep(ctx, storeID, func(a *models.WalletAccount) error {
		a.GoogleIssuer, a.GoogleKey = issuer, crypt.NewEncrypted(string(key))

		return nil
	})

	return err
}

// UnlinkApple and UnlinkGoogle stop new passes. Those that people saved stay in
// their wallets.
func UnlinkApple(ctx context.Context, storeID int64) error {
	_, err := keep(ctx, storeID, func(a *models.WalletAccount) error {
		a.AppleKey, a.AppleCertificate, a.AppleIssuer = crypt.NewEncrypted(""), "", ""

		return nil
	})

	return err
}

func UnlinkGoogle(ctx context.Context, storeID int64) error {
	_, err := keep(ctx, storeID, func(a *models.WalletAccount) error {
		a.GoogleIssuer, a.GoogleKey = "", crypt.NewEncrypted("")

		return nil
	})

	return err
}

func keep(ctx context.Context, storeID int64, change func(*models.WalletAccount) error) (models.WalletAccount, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (models.WalletAccount, error) {
		if _, err := model.Query[models.Store]().LockForUpdate().Find(ctx, storeID); err != nil {
			return models.WalletAccount{}, err
		}

		found, err := account(ctx, storeID)
		if err != nil {
			return found, err
		}
		if err := change(&found); err != nil {
			return found, err
		}

		return found, models.Save(ctx, found.ID, &found)
	})
}

// pass describes a ticket. The booking needs its tickets, and its date with the
// event and the article.
func pass(ctx context.Context, booking models.Booking, ticketID int64) (wallet.Pass, error) {
	if booking.Status != models.BookingConfirmed || booking.EventDate.CanceledAt != nil {
		return wallet.Pass{}, &Problem{"ticket", "This ticket isn't good for anything right now."}
	}

	at := slices.IndexFunc(booking.Tickets, func(t models.Ticket) bool { return t.ID == ticketID && t.CanceledAt == nil })
	if at < 0 {
		return wallet.Pass{}, &Problem{"ticket", "This ticket was canceled."}
	}

	d, event, shop := *booking.EventDate, *booking.EventDate.Event, store.From(ctx)

	// Several installations may share an account...
	sum := sha256.Sum256([]byte(shop.URL))
	prefix := "slate-" + hex.EncodeToString(sum[:4])

	p := wallet.Pass{
		ID: fmt.Sprintf("%s-ticket-%d", prefix, ticketID), Code: booking.Tickets[at].Code, Store: shop.Name,
		// Google keeps the first version of an event, so one that moved is another...
		EventID: fmt.Sprintf("%s-date-%d-%d", prefix, d.ID, d.StartsAt.Unix()),
		Event:   Title(event), Name: booking.Name, Place: event.Place, Address: event.Address, StartsAt: d.StartsAt.In(event.Zone()),
	}
	if d.EndsAt != nil {
		p.EndsAt = new(d.EndsAt.In(event.Zone()))
	}
	if len(booking.Tickets) > 1 {
		p.Number = fmt.Sprintf("%d of %d", at+1, len(booking.Tickets))
	}

	return p, nil
}

// ApplePass is the file that adds a ticket to Apple Wallet.
func ApplePass(ctx context.Context, booking models.Booking, ticketID int64) ([]byte, error) {
	p, err := pass(ctx, booking, ticketID)
	if err != nil {
		return nil, err
	}

	found, err := account(ctx, booking.StoreID)
	if err != nil {
		return nil, err
	}

	apple, err := wallet.OpenApple(ctx, found.AppleKey.Value, found.AppleCertificate, found.AppleIssuer)
	if err != nil {
		return nil, err
	}

	return apple.Sign(p)
}

// GooglePass is the link that adds a ticket to Google Wallet.
func GooglePass(ctx context.Context, booking models.Booking, ticketID int64) (string, error) {
	p, err := pass(ctx, booking, ticketID)
	if err != nil {
		return "", err
	}

	found, err := account(ctx, booking.StoreID)
	if err != nil {
		return "", err
	}

	google, err := wallet.OpenGoogle(found.GoogleIssuer, found.GoogleKey.Value)
	if err != nil {
		return "", err
	}

	return google.Link(ctx, p)
}
