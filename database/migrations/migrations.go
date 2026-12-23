package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_sessions_table", Run: createSessionsTable},
	{Name: "0001_01_01_000002_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000003_create_jobs_table", Run: createJobsTable},
	{Name: "2026_12_22_000000_add_role_to_users_table", Run: addRoleToUsersTable},
	{Name: "2026_12_22_000001_create_catalog_tables", Run: createCatalogTables},
	{Name: "2026_12_22_000002_create_inventory_tables", Run: createInventoryTables},
	{Name: "2026_12_22_000003_create_pricing_tables", Run: createPricingTables},
	{Name: "2026_12_22_000004_create_order_tables", Run: createOrderTables},
	{Name: "2026_12_22_000005_create_event_tables", Run: createEventTables},
	{Name: "2026_12_22_000006_create_integration_tables", Run: createIntegrationTables},
	{Name: "2026_12_22_000007_create_operations_tables", Run: createOperationsTables},
	{Name: "2026_12_22_000008_create_sync_tables", Run: createSyncTables},
	{Name: "2026_12_22_000009_add_progress_to_imports_table", Run: addProgressToImportsTable},
	{Name: "2026_12_22_000010_create_redirects_table", Run: createRedirectsTable},
	{Name: "2026_12_23_000000_shorten_product_image_addresses", Run: shortenProductImageAddresses},
	{Name: "2026_12_23_000001_add_image_to_variants_table", Run: addImageToVariantsTable},
	{Name: "2026_12_23_000002_add_weights", Run: addWeights},
	{Name: "2026_12_23_000003_create_download_tables", Run: createDownloadTables},
	{Name: "2026_12_23_000004_create_stored_images_table", Run: createStoredImagesTable},
	{Name: "2026_12_23_000005_add_cleaned_to_stored_images_table", Run: addCleanedToStoredImagesTable},
	{Name: "2026_12_23_000006_create_videos_table", Run: createVideosTable},
	{Name: "2026_12_23_000007_create_system_tables", Run: createSystemTables},
}
