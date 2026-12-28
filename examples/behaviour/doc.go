// Package behaviour pins what the library does where a page depends on it.
//
// facts_test.go holds behaviour the documentation states.
//
// pending_test.go holds behaviour the documentation does not describe because
// it is expected to change or looks like a defect. Each test passes while the
// pinned celeris commit still behaves that way. When a new pin changes it, the
// test fails: delete it and write the page that is now true.
package behaviour
