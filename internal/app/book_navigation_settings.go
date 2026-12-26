package app

// Global preferences for real controls of the shared book. Do not expose
// the old fixed-width drag handle, which the adaptive book replaced.
func (a *app) settingsBookNavigation(k *settingsKit) {
	k.row("一级图标样式", "经典与封面墙模式共享；短窗口始终采用紧凑图标。", func() {
		i := 0
		if !a.settings.BrowseIconsOnly {
			i = 1
		}
		if k.pick("book-primary-icons", "一级图标样式", &i, "仅图标", "图标与名称") {
			a.setBookIconsOnly(i == 0)
		}
	})
	k.row("默认有限墙模式", "所有封面墙共用此设置；开启后不重复铺陈，筛选时始终采用有限墙。", func() {
		k.toggle("book-finite-wall", "默认有限墙模式开关", &a.settings.BrowseHomeFinite, false, nil)
	})
}
