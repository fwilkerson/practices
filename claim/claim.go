// Package claim shortens the checks that a Go test writes most often. [Must] stops the test when its setup fails.
// [Holds] checks several conditions at once. [Diff] shows how two values differ.
//
// A test of a payment service uses all three:
//
//	_, errAuthorize := payments.Authorize(ctx, authorize)
//	_, errCapture := payments.Capture(ctx, capture)
//	claim.Must(t, errAuthorize, errCapture)
//
//	p, err := payments.Get(ctx, ref)
//	if err != nil || !claim.Holds(p.Status == "captured", p.Version == 4) {
//		t.Errorf("Get = %+v, %v; want captured at version 4", p, err)
//	}
//
//	got := payments.Events(ref)
//	if diff := claim.Diff(want, got); diff != "" {
//		t.Errorf("Events differ (-want +got):\n%s", diff)
//	}
//
// Only Must fails the test itself, with the setup error as the message. Holds and Diff return what they found, and the
// test writes the failure in Go's got/want form.
//
// Check a call's error before Holds, with ||, as the sample does. Then the test reads the reply only after the call
// succeeds. Don't pass err == nil to Holds: GoLand cannot see inside Holds, and may warn that the error is unchecked.
//
// Only tests and their helpers import this package.
package claim

import (
	"errors"
	"reflect"
	"slices"
	"testing"
	"uuid"

	"github.com/google/go-cmp/cmp"
)

// uuidText is the text of a UUID. go-cmp splits two long strings where they differ, so neither appears whole, unless a
// Comparer takes their type.
type uuidText string

// Diff shows how got differs from want, for a test's failure message. It returns "" when [reflect.DeepEqual] reports
// the two equal. Otherwise, a line from want starts with -, and a line from got with +:
//
//	  shop.Payment{
//	- 	Status:  "captured",
//	+ 	Status:  "authorized",
//	  	Version: 4,
//	  }
//
// Diff also compares unexported fields. A [uuid.UUID] appears as text, not as 16 bytes.
//
// An Equal method does not make two values equal to Diff. For example, [time.Time.Equal] ignores the location, but Diff
// reports noon in UTC and the same instant in New York as different.
//
// Compare the result only with "". The text comes from go-cmp's [cmp.Diff], which varies its spacing on purpose.
func Diff[T any](want, got T) string {
	if reflect.DeepEqual(want, got) {
		return ""
	}

	return cmp.Diff(want, got,
		// cmp.Diff panics on an unexported field unless an Exporter allows it.
		cmp.Exporter(func(reflect.Type) bool { return true }),
		cmp.Transformer("String", func(id uuid.UUID) uuidText { return uuidText(id.String()) }),
		cmp.Comparer(func(x, y uuidText) bool { return x == y }),
		cmp.FilterValues(equalMayHide, cmp.Comparer(func(_, _ any) bool { return false })),
	)
}

// Holds reports whether every condition is true, so a test can check several fields of a reply in one if statement.
//
// Go evaluates every condition before it calls Holds, so one condition cannot guard another. When items is empty,
// Holds(len(items) > 0, items[0] == "a") panics. Use && there instead.
func Holds(conditions ...bool) bool {
	return !slices.Contains(conditions, false)
}

// Must stops the test if any of errs is not nil, and reports each error. Use it for the setup that the rest of the test
// needs.
func Must(t testing.TB, errs ...error) {
	t.Helper()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
}

// cmp.Diff trusts an Equal method, so it would leave out two times that differ only in their location.
func equalMayHide(x, y any) bool {
	if reflect.DeepEqual(x, y) {
		return false
	}

	// Two types behind one interface can share an Equal method that accepts both.
	typ := reflect.TypeOf(x)
	if typ != reflect.TypeOf(y) {
		return true
	}

	// A struct that embeds a time.Time has its Equal(time.Time), which cannot compare two of the struct.
	equal, ok := typ.MethodByName("Equal")
	return ok && equal.Type.NumIn() == 2 && typ.AssignableTo(equal.Type.In(1))
}
