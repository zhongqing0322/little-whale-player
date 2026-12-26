package app

import (
	"fmt"
	"os"
	"runtime"
	"sort"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The opt-in native D3D tester drives the same buttons and real app faces
// as the user. No account data, service, music or generated GPU workload.
func TestBookSpineHardwareFrames(t *testing.T) {
	if os.Getenv("WHALE_BOOK_GPU_PROBE") == "" {
		t.Skip("opt-in isolated native D3D frame probe")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	a, tt := bookTurnFixture(t, false)
	probe, ok := any(tt).(residencyTester)
	if !ok {
		t.Fatal("use isolated hardware diagnostic module")
	}
	defer probe.CloseProbeGPU()
	probe.ProbeRefreshRate(144)
	tt.Frame()
	var frames []float64
	var before, after map[string]uint64
	for _, label := range []string{"曲库来源：本地曲库", "曲库来源：QQ 音乐", "搜索歌曲"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		before = probe.ProbeResidencySnapshot()
		steps := 0
		for ; steps < 100 && a.browseShell.turn.phase != 0; steps++ {
			start := time.Now()
			tt.Advance(time.Second / 144)
			frames = append(frames, float64(time.Since(start))/1e6)
		}
		after = probe.ProbeResidencySnapshot()
		fmt.Printf("BOOK_GPU target=%s sampled=%d frames=%d phase=%d physical=%dx%d\n",
			label, steps, residencyDelta(before, after, "frames"),
			a.browseShell.turn.phase, after["viewport_w"], after["viewport_h"])
		if steps < 5 || a.browseShell.turn.phase != 0 {
			t.Fatal("probe did not sample complete source transition", label)
		}
		tt.Advance(300 * time.Millisecond)
	}
	sort.Float64s(frames)
	fmt.Printf("BOOK_GPU_TOTAL steps=%d median=%.3fms p95=%.3fms max=%.3fms\n",
		len(frames), frames[len(frames)/2], frames[len(frames)*95/100], frames[len(frames)-1])
	if !a.browseShell.searchOpen {
		t.Fatal("real search face did not land")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Advance(time.Second)
	if a.browseShell.searchOpen || a.pl.Playing() {
		t.Fatal("probe changed playback or lost focus cancellation")
	}
}
