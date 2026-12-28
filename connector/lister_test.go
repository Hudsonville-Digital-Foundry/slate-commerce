package connector_test

import (
	"testing"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
)

func TestAskingPrice(t *testing.T) {
	for _, test := range []struct{ ours, percentage, endIn99, currency, want string }{
		{"2000", "10", "", "USD", "2200"},
		{"2000", "10", "false", "USD", "2200"},
		{"2000", "10", "true", "USD", "2299"},
		{"1999", "10", "true", "USD", "2199"},
		{"2000", "", "true", "USD", "2099"},
		{"1999", "0", "true", "USD", "1999"},
		{"20", "10", "true", "USD", "99"},
		{"2000", "-10", "true", "USD", "1899"},
		{"0", "10", "true", "USD", "0"},
		{"2000", "10", "true", "JPY", "2200"},
		{"2000", "10", "true", "KWD", "2990"},
		{"2995", "0", "true", "KWD", "3990"},
	} {
		account := &connector.Account{Currency: test.currency, Settings: map[string]string{
			connector.MarkUpSetting: test.percentage, connector.EndIn99Setting: test.endIn99,
		}}

		got, err := connector.AskingPrice(test.ours, account)
		if err != nil || got != test.want {
			t.Errorf("%+v: got %s, %v", test, got, err)
		}
	}
}
