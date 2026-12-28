package commands

import laravel "go.laravel.com"

var All = []laravel.Command{
	&CreateStaff{},
	&ResetSecondStep{},
	&DeploySite{},
	&Import{},
	&ImportWooCommerce{},
	&CopyImages{},
	&ProcessImages{},
	&ListStores{},
	&ShowStorage{},
	&Pause{},
	&Resume{},
}
