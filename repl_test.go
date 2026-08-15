package main

import (
	"fmt"
	"testing"
)

type testCase struct {
	input    string
	expected []string
}

type testSuite []testCase

func TestCleanInput(t *testing.T) {
	cases := []testCase{
		{
			input:    "  hello  world  ",
			expected: []string{"hello", "world"},
		},
		{
			input:    "Charmander Bulbasaur PIKACHU",
			expected: []string{"charmander", "bulbasaur", "pikachu"},
		},
	}

	for _, c := range cases {
		actual := CleanInput(c.input)

		if len(actual) != len(c.expected) {
			t.Errorf("length of actual is not equal to length of expected!")
		}
		for i := range actual {
			word := actual[i]
			expectedWord := c.expected[i]

			if word != expectedWord {
				t.Errorf("actual %s doesn't equal to expected %s", word, expectedWord)
			} else {
				fmt.Printf("Word %s is equal to expected.", word)
			}
		}
	}
}
