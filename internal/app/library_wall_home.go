package app

// One saved preference is shared across providers and collection/song walls.
// Search and plain detail pages are not repeating music-library canvases.
func (a *app) libraryWallFiniteToolAvailable() bool {
	return !a.wallUsesDetail()
}

func (a *app) toggleLibraryWallHomeFinite() {
	if !a.libraryWallFiniteToolAvailable() {
		return
	}
	a.settings.BrowseHomeFinite = !a.settings.BrowseHomeFinite
	if err := a.settings.save(); err != nil {
		a.say("finite-wall", "有限墙模式已切换，偏好未能保存")
	}
	a.redraw()
}
