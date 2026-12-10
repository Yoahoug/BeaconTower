package router

import "testing"

func TestToyRedirectLocation(t *testing.T) {
	cases := []struct {
		path string
		q    string
		want string
	}{
		{"/toy", "", "/?theme=toy"},
		{"/toy/", "", "/?theme=toy"},
		{"/toy/admin/mesh", "", "/admin/mesh?theme=toy"},
		{"/toy/admin/frp", "tab=deploy", "/admin/frp?tab=deploy&theme=toy"},
		{"/toy/", "theme=midnight", "/?theme=midnight"},
	}
	for _, tc := range cases {
		if got := toyRedirectLocation(tc.path, tc.q); got != tc.want {
			t.Fatalf("toyRedirectLocation(%q, %q) = %q, want %q", tc.path, tc.q, got, tc.want)
		}
	}
}
