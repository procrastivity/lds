# Backlog

This page lists deferred work. Each item gives enough detail that a later
session can pick it up alone, without the other items. An item leaves this
page when its work merges.

## Template-update follow-ups

The first version updates rendered pages with their recorded template
identity and variables. It does not switch template types, migrate
variable sets, or update raw exported override assets and guides.
Plan those surfaces separately before implementation.

Automatic three-way merging remains ADR-0002's stretch goal. Recovery
bundles retain its inputs. A restore command and cleanup of recovery
bundles or retained bases need separate designs. No automatic deletion
is authorized by the first-version command.
