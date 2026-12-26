package app

// Both presentations retain the same logical local-library root. The
// classic projection is a real all-songs list, not three redundant
// collection cards. Keeping the root identity preserves the wall's
// camera, selected collection and Back/Forward history across modes.
func (a *app) classicLocalLibraryRoot() bool {
	return !a.settings.BrowseWall && a.route == browseLanding(browseLocal)
}

func (a *app) sameClassicLocalSongs(r route) bool {
	// The already-open classic projection and its All Songs row are the
	// same view. A redundant click must not insert an identical Back entry.
	return a.classicLocalLibraryRoot() && r == (route{page: pageWhaleLibrary})
}
