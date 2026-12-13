package qqmusic

import (
	"encoding/json"
	"errors"
	"net"
	"testing"
)

func TestQQAvailabilityKeepsPaymentCopyrightAndNetworkDistinct(t *testing.T) {
	cases := []struct {
		raw  string
		want PlayStatus
	}{
		{`{"action":{"switch":16897793,"msgid":13,"alert":41},"pay":{"pay_play":1}}`, PlayVIP},
		{`{"pay":{"pay_play":1}}`, PlayPaid},
		{`{"action":{"switch":134217729}}`, PlayBlocked},
		{`{"action":{"reason":"暂无版权"}}`, PlayNoRights},
		{`{"action":{"msgid":23,"alert":35},"reason":"可能存在地区限制"}`, PlayUnknown},
		{`{}`, PlayUnknown},
	}
	for _, tc := range cases {
		var raw object
		if err := json.Unmarshal([]byte(tc.raw), &raw); err != nil {
			t.Fatal(err)
		}
		if got := catalogPlayStatus(raw); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.raw, got, tc.want)
		}
	}
	if got := PlaybackFailure(ErrUnavailable); got != PlayBlocked {
		t.Errorf("missing URL = %q", got)
	}
	if got := PlaybackFailure(ErrNoCopyright); got != PlayNoRights {
		t.Errorf("copyright = %q", got)
	}
	if got := PlaybackFailure(&net.DNSError{Err: "lookup failed"}); got != PlayNetwork {
		t.Errorf("DNS error = %q", got)
	}
	if got := PlaybackFailure(errors.New("unknown QQ result")); got != PlayUnknown {
		t.Errorf("unknown error = %q", got)
	}
}
