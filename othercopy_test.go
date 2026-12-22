package main

import "testing"

func TestDifferentCopy(t *testing.T) {
	const store = `C:\Program Files\WindowsApps\SecondShift_1.0_x64__abc\`
	for _, c := range []struct {
		name          string
		mine, running string
		packaged      bool
		want          bool
	}{
		{"opened twice", `C:\Apps\App-2.exe`, `c:\apps\app-2.EXE`, false, false},
		{"an older test copy beside it", `C:\Apps\App-2.exe`, `C:\Apps\App-1.exe`, false, true},
		{"the Store version is running", `C:\Apps\App-2.exe`, store + "App.exe", false, true},
		{"the Store version's own sign-in copy", store + "App.exe", store + "AppStartup.exe", true, false},
		{"a test copy is running", store + "App.exe", `C:\Apps\App-2.exe`, true, true},
		{"Windows didn't say", `C:\Apps\App-2.exe`, "", false, false},
	} {
		if got := differentCopy(c.mine, c.running, c.packaged); got != c.want {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}
