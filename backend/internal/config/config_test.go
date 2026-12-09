package config

import (
	"reflect"
	"testing"
)

func TestSplitList(t *testing.T) {
	got := splitList(" Uaaa, ,Ubbb ,")
	if !reflect.DeepEqual(got, []string{"Uaaa", "Ubbb"}) {
		t.Fatalf("got %v", got)
	}
	if len(splitList("")) != 0 {
		t.Fatal("empty should give no ids")
	}
}
