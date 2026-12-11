# Backlog

This page lists deferred work. Each item gives enough detail that a later
session can pick it up alone, without the other items. An item leaves this
page when its work merges.

## Override templates as merge bases

When `init` or `new` renders from a project or user override, the
manifest's `template` hash points at bytes that lds does not keep. When the
override changes, the merge base is lost. See init plan step 5, and
[ADR-0002](../decisions/0002-embedded-templates-and-manifest.md).

Settle this with the template export verb from ADR-0002.
