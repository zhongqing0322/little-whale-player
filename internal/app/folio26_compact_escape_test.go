package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

func TestFolia26CompactEscapeReturn(t *testing.T) {
	for _, reduced := range []bool{true, false} {
		t.Run(fmt.Sprint(reduced), func(t *testing.T) {
			a, tt := dockFixture(t, 880, 580, reduced)
			want := takeSharedStillSnapshot(a)
			for i := 0; i < 3; i++ {
				tt.Move(440, 577)
				tt.Advance(time.Second)
				dockSettle(tt)
				if err := tt.Click("打开正在播放"); err != nil {
					t.Fatal(err)
				}
				immersiveSettle(tt)
				if !a.nowPlaying || !a.npOpen || !a.npImmersiveActive() {
					t.Fatalf("entry[%d] stage=%v, open=%v", i, a.nowPlaying, a.npOpen)
				}
				// Once via UI, focus a real option and dismiss its real
				// panel before returning, to exercise focus and modal order.
				if i == 1 {
					if err := tt.Click("展开播放面板"); err != nil {
						t.Fatal(err)
					}
					immersiveSettle(tt)
					if err := tt.Click("更多外观设置"); err != nil {
						t.Fatal(err)
					}
					immersiveSettle(tt)
					if !a.more.npImmersive.appearanceOpen {
						t.Fatal("appearance panel did not open")
					}
					// The new Monet quick options may supply a tooltip under the
					// mouse after the sheet changes. MyGo gives that overlay
					// Escape priority; isolate the actual sheet keyboard path.
					tt.Move(420, 150)
					immersiveSettle(tt)
					tt.Key(0, ui.KeyEscape)
					immersiveSettle(tt)
					if a.more.npImmersive.appearanceOpen || !a.more.npImmersive.panelOpen || !a.nowPlaying {
						t.Fatalf("first Esc must return to right controls: panel=%v appearance=%v stage=%v", a.more.npImmersive.panelOpen, a.more.npImmersive.appearanceOpen, a.nowPlaying)
					}
					tt.Key(0, ui.KeyEscape)
					immersiveSettle(tt)
					if a.more.npImmersive.panelOpen || !a.nowPlaying {
						t.Fatal("second Esc must close only the right panel")
					}

				}
				st := &a.more.npImmersive
				t.Logf("before Esc[%d]: panel=%v appearance=%v comments=%v full=%v find=%v menus=%v dialogs=%d", i, st.panelOpen, st.appearanceOpen, a.npCommentsOut(), a.npFull, a.wallState.find.open, a.menu.open, a.dialogsUp)
				tt.Key(0, ui.KeyEscape)
				immersiveSettle(tt)
				if a.nowPlaying || a.npOpen {
					t.Fatalf("Esc[%d] failed: stage=%v open=%v panel=%v appearance=%v comments=%v full=%v find=%v menus=%v dialogs=%d", i, a.nowPlaying, a.npOpen, st.panelOpen, st.appearanceOpen, a.npCommentsOut(), a.npFull, a.wallState.find.open, a.menu.open, a.dialogsUp)
				}
				assertSharedStillSnapshot(t, a, want)
			}
		})
	}
}
