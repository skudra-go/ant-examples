// Package typo misspells a column and a relation with each library, in
// typo.go, which builds only with -tags typo:
//
//	go build -tags typo ./typo
//
// fails on ant's lines, and on nothing else: Laravel's strings compile, and
// tests/feature/typo_test.go shows them panicking when the query is built.
package typo
