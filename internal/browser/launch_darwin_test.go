//go:build darwin

package browser

import "testing"

func TestAppBundlePath(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{
			in:   "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			want: "/Applications/Google Chrome.app",
		},
		{
			in:   "/Users/test/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
			want: "/Users/test/Applications/Brave Browser.app",
		},
		{
			in:   "/Applications/Custom.APP/Contents/MacOS/Custom",
			want: "/Applications/Custom.APP",
		},
		{
			in:   "/usr/local/bin/chromium",
			want: "",
		},
	}

	for _, tc := range cases {
		if got := appBundlePath(tc.in); got != tc.want {
			t.Errorf("appBundlePath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
