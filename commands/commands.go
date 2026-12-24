package commands

import laravel "go.laravel.com"

var All = []laravel.Command{
	&CreateStaff{},
	&DeploySite{},
	&Import{},
	&ImportWooCommerce{},
	&CopyImages{},
	&ProcessImages{},
	&ListStores{},
	&Pause{},
	&Resume{},
}
