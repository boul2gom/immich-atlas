package collector

import (
	"container/heap"
	"github.com/guimartins/immich-atlas/internal/models"
)

// VideoHeapSize is a min-heap by size
type VideoHeapSize []models.VideoEntry

func (h VideoHeapSize) Len() int           { return len(h) }
func (h VideoHeapSize) Less(i, j int) bool { return h[i].Size < h[j].Size }
func (h VideoHeapSize) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *VideoHeapSize) Push(x any)        { *h = append(*h, x.(models.VideoEntry)) }
func (h *VideoHeapSize) Pop() any {
	old := *h
	n := len(old)
	x := old[n-1]
	*h = old[0 : n-1]
	return x
}

func PushSize(h *VideoHeapSize, v models.VideoEntry, max int) {
	if h.Len() < max {
		heap.Push(h, v)
	} else if (*h)[0].Size < v.Size {
		heap.Pop(h)
		heap.Push(h, v)
	}
}

// VideoHeapDuration is a min-heap by duration
type VideoHeapDuration []models.VideoEntry

func (h VideoHeapDuration) Len() int           { return len(h) }
func (h VideoHeapDuration) Less(i, j int) bool { return h[i].DurationSec < h[j].DurationSec }
func (h VideoHeapDuration) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *VideoHeapDuration) Push(x any)        { *h = append(*h, x.(models.VideoEntry)) }
func (h *VideoHeapDuration) Pop() any {
	old := *h
	n := len(old)
	x := old[n-1]
	*h = old[0 : n-1]
	return x
}

func PushDuration(h *VideoHeapDuration, v models.VideoEntry, max int) {
	if h.Len() < max {
		heap.Push(h, v)
	} else if (*h)[0].DurationSec < v.DurationSec {
		heap.Pop(h)
		heap.Push(h, v)
	}
}
