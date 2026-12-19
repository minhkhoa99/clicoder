// Package harness loads the prompt sections around the model.
package harness

// Harness is the ordered prompt sections and their content hash.
type Harness struct {
	Sections []string
	Hash     string
}
