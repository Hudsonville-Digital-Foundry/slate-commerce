// Package regions knows the states and provinces of the countries whose
// addresses always have one.
package regions

import (
	"slices"
	"strings"
)

type Region struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// ByCountry has what the postal services accept, so the US also has its
// territories and the military.
var ByCountry = map[string][]Region{
	"US": {
		{"AL", "Alabama"},
		{"AK", "Alaska"},
		{"AZ", "Arizona"},
		{"AR", "Arkansas"},
		{"CA", "California"},
		{"CO", "Colorado"},
		{"CT", "Connecticut"},
		{"DE", "Delaware"},
		{"DC", "District of Columbia"},
		{"FL", "Florida"},
		{"GA", "Georgia"},
		{"HI", "Hawaii"},
		{"ID", "Idaho"},
		{"IL", "Illinois"},
		{"IN", "Indiana"},
		{"IA", "Iowa"},
		{"KS", "Kansas"},
		{"KY", "Kentucky"},
		{"LA", "Louisiana"},
		{"ME", "Maine"},
		{"MD", "Maryland"},
		{"MA", "Massachusetts"},
		{"MI", "Michigan"},
		{"MN", "Minnesota"},
		{"MS", "Mississippi"},
		{"MO", "Missouri"},
		{"MT", "Montana"},
		{"NE", "Nebraska"},
		{"NV", "Nevada"},
		{"NH", "New Hampshire"},
		{"NJ", "New Jersey"},
		{"NM", "New Mexico"},
		{"NY", "New York"},
		{"NC", "North Carolina"},
		{"ND", "North Dakota"},
		{"OH", "Ohio"},
		{"OK", "Oklahoma"},
		{"OR", "Oregon"},
		{"PA", "Pennsylvania"},
		{"RI", "Rhode Island"},
		{"SC", "South Carolina"},
		{"SD", "South Dakota"},
		{"TN", "Tennessee"},
		{"TX", "Texas"},
		{"UT", "Utah"},
		{"VT", "Vermont"},
		{"VA", "Virginia"},
		{"WA", "Washington"},
		{"WV", "West Virginia"},
		{"WI", "Wisconsin"},
		{"WY", "Wyoming"},
		{"AS", "American Samoa"},
		{"GU", "Guam"},
		{"MP", "Northern Mariana Islands"},
		{"PR", "Puerto Rico"},
		{"VI", "U.S. Virgin Islands"},
		{"AA", "Armed Forces Americas"},
		{"AE", "Armed Forces Europe"},
		{"AP", "Armed Forces Pacific"},
	},
	"CA": {
		{"AB", "Alberta"},
		{"BC", "British Columbia"},
		{"MB", "Manitoba"},
		{"NB", "New Brunswick"},
		{"NL", "Newfoundland and Labrador"},
		{"NT", "Northwest Territories"},
		{"NS", "Nova Scotia"},
		{"NU", "Nunavut"},
		{"ON", "Ontario"},
		{"PE", "Prince Edward Island"},
		{"QC", "Quebec"},
		{"SK", "Saskatchewan"},
		{"YT", "Yukon"},
	},
}

// Code turns what someone typed, such as Hawaii or hi, into the region's code.
// What it doesn't know stays as it is, in capitals.
func Code(country, typed string) string {
	typed = strings.TrimSpace(typed)
	for _, region := range ByCountry[country] {
		if strings.EqualFold(typed, region.Code) || strings.EqualFold(typed, region.Name) {
			return region.Code
		}
	}

	return strings.ToUpper(typed)
}

// Valid says whether a country can have a region with this code. Countries that
// aren't listed here can have any.
func Valid(country, code string) bool {
	known, listed := ByCountry[country]

	return code != "" && (!listed || slices.ContainsFunc(known, func(r Region) bool { return r.Code == code }))
}
