package commands

import laravel "go.laravel.com"

var All = []laravel.Command{
	&SetupLink{},
	&CreateStaff{},
	&ResetSecondStep{},
	&DeploySite{},
	&Import{},
	&ImportWooCommerce{},
	&CopyImages{},
	&ProcessImages{},
	&ListStores{},
	&ShowStorage{},
	&RecordBackup{},
	&CopyBackup{}, &OpenBackup{},
	&Pause{},
	&Resume{},
}
