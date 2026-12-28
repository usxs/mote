package model

type BulkResult struct {
	Applied []int64 `json:"applied"`
	Skipped []int64 `json:"skipped"`
}

// RecycleItem is one row in the unified recycle-bin listing.
type RecycleItem struct {
	Kind      string `json:"kind"`
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	Slug      string `json:"slug"`
	Status    string `json:"status"`
	DeletedAt int64  `json:"deleted_at"`
	UpdatedAt int64  `json:"updated_at"`
}

// ContentTarget identifies one content row for mixed-kind bulk operations.
type ContentTarget struct {
	Kind string `json:"kind"`
	ID   int64  `json:"id"`
}

// BulkTargetResult reports applied and skipped mixed-kind targets.
type BulkTargetResult struct {
	Applied []ContentTarget `json:"applied"`
	Skipped []ContentTarget `json:"skipped"`
}
