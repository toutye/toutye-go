package toutye

import (
	"iter"
	"time"
)

// pageCursor is where the next page starts: after the item with this time and id.
type pageCursor struct {
	before   *time.Time
	beforeID *string
}

// autoPage yields every item of every page, newest first. While a page says hasMore, the next
// page is asked with before = the last item's time and beforeId = its id.
func autoPage[T any](fetch func(pageCursor) ([]T, bool, error), start pageCursor, key func(T) (time.Time, string)) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		cur := start
		for {
			items, hasMore, err := fetch(cur)
			if err != nil {
				var zero T
				yield(zero, err)
				return
			}
			for _, it := range items {
				if !yield(it, nil) {
					return
				}
			}
			if !hasMore || len(items) == 0 {
				return
			}
			at, id := key(items[len(items)-1])
			if cur.before != nil && cur.beforeID != nil && at.Equal(*cur.before) && id == *cur.beforeID {
				return // the cursor did not move: never loop
			}
			cur = pageCursor{before: &at, beforeID: &id}
		}
	}
}
