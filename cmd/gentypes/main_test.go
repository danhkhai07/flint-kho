package main

import (
	"os"
	"testing"
)

func TestTypesAreUpToDate(t *testing.T) {
	have, err := os.ReadFile("../../" + target)
	if err != nil || string(have) != generate() {
		t.Fatal("web/src/shared/types.gen.ts is out of date: run make types", err)
	}
}
