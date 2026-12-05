package process

import (
	"slices"
	"testing"
)

func TestEnvList(t *testing.T) {
	got := EnvList(map[string]string{
		"B": "2",
		"A": "1",
	})
	want := []string{"A=1", "B=2"}
	if !slices.Equal(got, want) {
		t.Errorf("EnvList() = %v, want %v", got, want)
	}
}

func TestEnvListEmpty(t *testing.T) {
	if got := EnvList(nil); len(got) != 0 {
		t.Errorf("EnvList(nil) = %v, want empty", got)
	}
}

func TestMergeEnv(t *testing.T) {
	got := MergeEnv([]string{"A=1", "B=2", "NOVALUE"}, []string{"B=3", "C=4"})
	want := []string{"A=1", "NOVALUE", "B=3", "C=4"}
	if !slices.Equal(got, want) {
		t.Errorf("MergeEnv() = %v, want %v", got, want)
	}
}
