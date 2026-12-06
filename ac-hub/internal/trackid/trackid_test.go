package trackid

import "testing"

func TestTrackIDNormalization(t *testing.T) {
	if got := StripCSP("csp/2651/../spa"); got != "spa" {
		t.Fatalf("StripCSP(csp/2651/../spa) = %q, want %q", got, "spa")
	}
	if got := StripCSP("spa"); got != "spa" {
		t.Fatalf("StripCSP(spa) = %q, want %q", got, "spa")
	}
	if got := Make("csp/2651/../ks_nordschleife", "endurance"); got != "ks_nordschleife|endurance" {
		t.Fatalf("Make = %q, want %q", got, "ks_nordschleife|endurance")
	}
	if got := Make("csp/2651/../spa", ""); got != "spa" {
		t.Fatalf("Make without layout = %q, want %q", got, "spa")
	}
	if got := NormalizeID("csp/2651/../spa"); got != "spa" {
		t.Fatalf("NormalizeID = %q, want %q", got, "spa")
	}
	if got := NormalizeID("csp/2651/../ks_nordschleife|endurance"); got != "ks_nordschleife|endurance" {
		t.Fatalf("NormalizeID with layout = %q, want %q", got, "ks_nordschleife|endurance")
	}
	tr, lay := Split("csp/2651/../ks_nordschleife|endurance")
	if tr != "ks_nordschleife" || lay != "endurance" {
		t.Fatalf("Split = (%q, %q), want (ks_nordschleife, endurance)", tr, lay)
	}
}
