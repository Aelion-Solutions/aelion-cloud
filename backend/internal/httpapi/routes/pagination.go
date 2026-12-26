package routes

import (
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
)

const (
	defaultPageLimit = 50
	minPageLimit     = 1
	maxPageLimit     = 500
)

type pageQuery struct {
	requested bool
	limit     int
	offset    int
}

// parseOptionalPagination parses optional ?limit & ?offset parameters for list
// endpoints that default to returning all rows when both parameters are omitted.
func parseOptionalPagination(q url.Values) (pageQuery, bool) {
	rawLimit := strings.TrimSpace(q.Get("limit"))
	rawOffset := strings.TrimSpace(q.Get("offset"))
	if rawLimit == "" && rawOffset == "" {
		return pageQuery{requested: false}, true
	}

	limit := defaultPageLimit
	if rawLimit != "" {
		n, err := strconv.Atoi(rawLimit)
		if err != nil || n < minPageLimit || n > maxPageLimit {
			return pageQuery{}, false
		}
		limit = n
	}

	offset := 0
	if rawOffset != "" {
		n, err := strconv.Atoi(rawOffset)
		if err != nil || n < 0 || n > math.MaxInt32 {
			return pageQuery{}, false
		}
		offset = n
	}

	return pageQuery{requested: true, limit: limit, offset: offset}, true
}

// parseBoundedPagination parses ?limit & ?offset for endpoints that always paginate
// (logs, jobs), enforcing valid integers when supplied while preserving defaultLimit.
func parseBoundedPagination(q url.Values, defaultLimit int) (limit, offset int, ok bool) {
	limit = defaultLimit
	if rawLimit := strings.TrimSpace(q.Get("limit")); rawLimit != "" {
		n, err := strconv.Atoi(rawLimit)
		if err != nil || n < minPageLimit || n > maxPageLimit {
			return 0, 0, false
		}
		limit = n
	}
	offset = 0
	if rawOffset := strings.TrimSpace(q.Get("offset")); rawOffset != "" {
		n, err := strconv.Atoi(rawOffset)
		if err != nil || n < 0 || n > math.MaxInt32 {
			return 0, 0, false
		}
		offset = n
	}
	return limit, offset, true
}

// paginateSlice slices items according to pq and builds accurate PaginationMeta.
// When pq.requested is false, all items are returned with limit=total, offset=0, hasMore=false.
func paginateSlice[T any](items []T, pq pageQuery) ([]T, respond.PaginationMeta) {
	if items == nil {
		items = make([]T, 0)
	}
	total := len(items)
	if !pq.requested {
		return items, respond.PaginationMeta{
			Total:   total,
			Limit:   total,
			Offset:  0,
			HasMore: false,
		}
	}
	start := pq.offset
	if start > total {
		start = total
	}
	end := start + pq.limit
	if end > total {
		end = total
	}
	page := items[start:end]
	if page == nil {
		page = make([]T, 0)
	}
	return page, respond.PaginationMeta{
		Total:   total,
		Limit:   pq.limit,
		Offset:  pq.offset,
		HasMore: end < total,
	}
}

func respondInvalidPagination(w http.ResponseWriter) {
	respond.ValidationError(w, "Invalid pagination parameters: limit must be 1..500 and offset must be >= 0")
}
