package whale

import (
	"testing"
	"time"
)

func TestExternalSourcesRemainSeparate(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.Local)
	s := &Stats{StartedAt: now.UnixMilli(), Days: map[string]Day{"2026-12-18": {Tracks: map[string]TrackUse{
		"local": {ID: "l", Source: SourceLocal, MS: 1000}, "bili": {ID: "b", Source: SourceBilibili, MS: 3000},
	}}}}
	all := s.Summary(Range{Days: 1, Source: "all"}, now)
	if all.TotalMS != 4000 || all.LocalMS != 1000 || all.BilibiliMS != 3000 || all.ListenedDays != 1 {
		t.Fatalf("wrong source totals: %+v", all)
	}
	for _, source := range []string{SourceBilibili} {
		one := s.Summary(Range{Days: 1, Source: source}, now)
		if one.TrackCount != 1 || one.LocalMS != 0 {
			t.Fatal("source filter counted unrelated tracks")
		}
	}
}
