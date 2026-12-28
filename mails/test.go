package mails

import (
	"go.laravel.com/mail"

	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Test is an email that someone sends themselves to see whether that works.
type Test struct {
	Store string
	Name  string

	from sender
}

func NewTest(from *store.Store, name string) Test {
	return Test{Store: from.Name, Name: name, from: sender{from}}
}

func (m Test) Build() mail.Message {
	return m.from.sign(mail.Message{Subject: "Email works for " + m.Store, View: "mails.test", Data: m})
}
