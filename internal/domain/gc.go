package domain

import (
	"sort"
	"time"
)

// GCPlan is the derived decision of one attachment garbage-collection pass:
// which tombstone rows may be hard-deleted and which stored blobs no
// surviving row references anymore. It is a decision only — applying it
// (purging rows, deleting blobs) is the application layer's job, and both
// lists are ordered so repeated passes over equal inputs are byte-identical.
type GCPlan struct {
	PurgeIDs []string `json:"purge_ids"` // tombstones older than the grace cutoff, ascending
	FreeKeys []string `json:"free_keys"` // storage keys with no surviving reference, ascending
}

// GarbageCollect decides what one GC pass may destroy, over read-only
// snapshots: every attachment row (live and tombstoned) and every key the
// blob store currently holds. blobKeys is what makes crash-orphans visible —
// a blob written between blobs.Put and CreateAttachment appears in no row at
// all.
//
// cutoff is the grace boundary: a tombstone is purged only when DeletedAt is
// strictly before it. A nil cutoff means orphan-only mode (grace days = 0):
// no row is ever purged, so only row-less keys are freed.
//
// The invariant this function exists to hold: a key is freed only when no
// row that survives the purge references it. The application may apply the
// plan in any order without risking a dangling reference — rows are purged
// first, and the reference set was computed as "after that purge".
func GarbageCollect(rows []*Attachment, blobKeys []string, cutoff *time.Time) GCPlan {
	purge := []string{}
	purged := map[string]bool{}
	if cutoff != nil {
		for _, r := range rows {
			if r == nil || r.DeletedAt == nil {
				continue
			}
			if r.DeletedAt.Before(*cutoff) {
				purge = append(purge, r.ID)
				purged[r.ID] = true
			}
		}
		sort.Strings(purge)
	}

	referenced := map[string]bool{}
	for _, r := range rows {
		if r == nil || purged[r.ID] {
			continue // purged rows free their keys with them
		}
		if r.StorageKey != "" {
			referenced[r.StorageKey] = true
		}
		if r.PreviewKey != "" {
			referenced[r.PreviewKey] = true
		}
		if r.SourceKey != "" {
			referenced[r.SourceKey] = true
		}
	}

	free := []string{}
	seen := map[string]bool{}
	for _, k := range blobKeys {
		if referenced[k] || seen[k] {
			continue
		}
		seen[k] = true
		free = append(free, k)
	}
	sort.Strings(free)

	return GCPlan{PurgeIDs: purge, FreeKeys: free}
}
