package repl

import "strings"

func CleanInput(text string) []string {
	var result []string = strings.Split(text, " ")
	result = filterEmpty(result)
	result = downCased(result)

	return result
}

func filterEmpty(input []string) []string {
	// Pre-allocate with 0 length but same capacity as input
	// to avoid multiple memory re-allocations
	result := make([]string, 0, len(input))

	for _, s := range input {
		if s != "" {
			result = append(result, s)
		}
	}
	return result
}

func downCased(input []string) []string {
	uppercased := make([]string, len(input))
	for i, name := range input {
		uppercased[i] = strings.ToLower(name)
	}

	return uppercased
}
