package handlers

// Paginated is the standard response shape for list endpoints that support limit/offset pagination.
// `total` is the total number of items matching the filter, ignoring limit/offset.
type Paginated[T any] struct {
	Items []T  `json:"items"`
	Total int64 `json:"total"`
}

