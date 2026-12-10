This folder holds the retired versions of lds's templates, one file for
each version. A file's name is the sha256 of its bytes, in lowercase hex,
with no extension. Never edit a file here.

When you change a template under assets/templates/, first copy its old
bytes here, under the old hash. Then add the new hash to
internal/templates/history.lock. The tests in internal/templates fail
until both are done.

The Go code reads only the files with a hash name. It ignores this file
and its own source, which the embed pattern also matches.
