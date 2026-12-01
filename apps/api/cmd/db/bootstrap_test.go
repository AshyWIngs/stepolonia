package main

import (
	"context"
	"testing"
)

func TestBootstrapRejectsSecretArguments(t *testing.T) {
	for _, args := range [][]string{{commandBootstrapAdmin, "password"}, {commandBootstrapAdmin, "--password=secret"}} {
		if validateCommand(args) == nil {
			t.Fatal("bootstrap accepted secret-bearing arguments")
		}
	}
	if err := validateCommand([]string{commandBootstrapAdmin}); err != nil {
		t.Fatal(err)
	}
}

func TestBootstrapRejectsRedirection(t *testing.T) {
	if err := runBootstrap(context.Background()); err == nil {
		t.Fatal("nonterminal bootstrap must fail closed")
	}
}
