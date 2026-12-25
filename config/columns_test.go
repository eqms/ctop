package config

import (
	"slices"
	"testing"
)

func TestSetColumnsIgnoresUnusableNames(t *testing.T) {
	tests := []struct {
		name string
		in   []string
		want []string
	}{
		{"unknown", []string{"name", "nosuchcolumn", "cpu"}, []string{"name", "cpu"}},
		{"duplicate", []string{"name", "cpu", "name"}, []string{"name", "cpu"}},
		{"empty", []string{""}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			GlobalParams, GlobalSwitches, GlobalColumns = nil, nil, nil
			Init()
			SetColumns(tt.in)
			if got := EnabledColumns(); !slices.Equal(got, tt.want) {
				t.Errorf("EnabledColumns() = %v, want %v", got, tt.want)
			}
			if len(GlobalColumns) != len(defaultColumns) {
				t.Errorf("%d columns left, want %d", len(GlobalColumns), len(defaultColumns))
			}
		})
	}
}

// Rows are built in connector goroutines while the columns menu edits the list.
func TestConcurrentColumnEditAndRead(t *testing.T) {
	GlobalParams, GlobalSwitches, GlobalColumns = nil, nil, nil
	Init()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 200 {
			EnabledColumns()
		}
	}()
	for range 200 {
		ColumnToggle("cpu")
		ColumnLeft("cpu")
		ColumnRight("cpu")
	}
	<-done
}
