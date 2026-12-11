package sessionmeta

import "time"

// LocalCompactionSpan is transient native evidence not representable by schema v2.
// It is never serialized into a Dataset or silently attached to a compacted event.
type LocalCompactionSpan struct {
	Item       string     `json:"item"`
	Session    string     `json:"session"`
	Turn       string     `json:"turn,omitempty"`
	ObservedAt time.Time  `json:"observed_at"`
	Started    *time.Time `json:"started"`
	Ended      *time.Time `json:"ended"`
}
type CompactionSpan struct {
	LocalCompactionSpan
	ObservedMS *float64 `json:"observed_lifecycle_ms"`
	Provenance string   `json:"provenance"`
}
