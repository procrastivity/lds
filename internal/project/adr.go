package project

import "regexp"

// ADRName matches an ADR file name, NNNN-kebab-title.md, and captures its
// four-digit number. lds check and lds shape validate apply it to the
// pages directly in the decisions layer folder.
var ADRName = regexp.MustCompile(`^([0-9]{4})-[a-z0-9]+(?:-[a-z0-9]+)*\.md$`)
