// File: "custom_test.go"

package session

import "testing"

func TestSessionLabels(t *testing.T) {
	s := &Session{}
	if err := s.SetLabel(2, "important"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetLabel(3, "later"); err != nil {
		t.Fatal(err)
	}
	labels := s.Labels()
	if labels[2].Label != "important" || labels[3].Label != "later" || labels[2].Time == "" {
		t.Fatalf("labels = %+v", labels)
	}
	if err := s.SetLabel(2, ""); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Labels()[2]; ok {
		t.Fatalf("cleared label still present: %+v", s.Labels())
	}
	if err := s.SetLabel(0, "x"); err == nil {
		t.Fatalf("zero index accepted")
	}
}

// EOF: "custom_test.go"
