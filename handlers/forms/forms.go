// Package forms holds what several pages and APIs ask shoppers for.
package forms

import (
	"strings"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/reviews"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/regions"
)

type Address struct{ models.Address }

func (a *Address) Rules() validation.Rules {
	return validation.For(a,
		rule.Field(&a.FirstName, rule.Required, rule.Max(100)),
		rule.Field(&a.LastName, rule.Required, rule.Max(100)),
		rule.Field(&a.Company, rule.Max(100)),
		rule.Field(&a.Address1, rule.Required, rule.Max(255)),
		rule.Field(&a.Address2, rule.Max(255)),
		rule.Field(&a.City, rule.Required, rule.Max(100)),
		rule.Field(&a.Region, rule.Max(100)),
		rule.Field(&a.PostalCode, rule.Max(20)),
		rule.Field(&a.Country, rule.Required, rule.Regex(`^[A-Za-z]{2}$`)),
		rule.Field(&a.Phone, rule.Max(30)),
	)
}

// Tidy returns the address with its codes in capitals.
func (a Address) Tidy() models.Address {
	a.Country = strings.ToUpper(a.Country)
	a.Region = regions.Code(a.Country, a.Region)

	return a.Address
}

type Review struct {
	Rating int    `json:"rating"`
	Title  string `json:"title"`
	Body   string `json:"body"`
	Name   string `json:"name"`
}

const stars = "Choose between one and five stars."

func (f *Review) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Rating, rule.Required.Message(stars), rule.Between(1, 5).Message(stars)),
		rule.Field(&f.Title, rule.Max(150)),
		rule.Field(&f.Body, rule.Max(5000)),
		rule.Field(&f.Name, rule.Max(60)),
	)
}

func (f Review) Describe() reviews.Review {
	return reviews.Review{Rating: f.Rating, Title: f.Title, Body: f.Body, Name: f.Name}
}
