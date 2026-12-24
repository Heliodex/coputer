package net

import (
	"testing"

	"github.com/Heliodex/coputer/bundle"
	"github.com/Heliodex/coputer/wallflower/client"
	"github.com/Heliodex/coputer/wallflower/keys"
)

// needExecution skips a test if the execution server isn't running on this machine.
func needExecution(t *testing.T) {
	t.Helper()

	if _, err := client.Execution.GetProfile(keys.PK{}); err != nil {
		t.Skip("needs a running execution server:", err)
	}
}

func TestExec(t *testing.T) {
	needExecution(t)

	for _, test := range webTests {
		t.Log("-- Testing", test.Name)

		b, err := bundle.Bundle(testProgramPath + "/" + test.Name)
		if err != nil {
			t.Fatal(err)
		}

		// lel nil pk
		if _, err = client.Execution.StoreProgram(keys.PK{}, test.Name, b); err != nil {
			t.Fatal(err)
		}

		res, err := client.Execution.StartWebProgram(keys.PK{}, test.Name, test.Args)
		if err != nil {
			t.Fatal(err)
		}

		if err := test.Rets.Equal(res); err != nil {
			t.Fatal("unexpected response:", err)
		}

		t.Log(string(res.Body))
	}
}
