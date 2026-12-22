package main

import "strings"

var otherCopyText = "Another copy of DropTrace is already running, so this one (version " + Version + ") didn't open.\n\nTo use this one, right-click the DropTrace icon by the clock and choose Exit. If you don't see the icon, click the ^ arrow first. Then open this one again."

// differentCopy compares this program's file with the one that's already running. A Store
// install runs from two files in one folder, so there the folder is what counts. When
// Windows didn't say what's running, it's taken to be the same.
func differentCopy(mine, running string, packaged bool) bool {
	if running == "" || strings.EqualFold(mine, running) {
		return false
	}
	folder := func(p string) string { return p[:strings.LastIndexAny(p, `\/`)+1] }
	return !packaged || !strings.EqualFold(folder(mine), folder(running))
}
