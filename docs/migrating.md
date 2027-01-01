# Upgrading

This page lists, newest first, what a change asks of a program that uses releasename.

## The module has a new name

releasename has moved to the organisation escarcelle, and its module is `go.escarcelle.dev/releasename` now. The packages are `go.escarcelle.dev/releasename/upstream` and `go.escarcelle.dev/releasename/episode`.

- **Replace `github.com/cplieger/releasename` with `go.escarcelle.dev/releasename`** in every import, run `go get go.escarcelle.dev/releasename@latest` and then `go mod tidy`. Nothing else in your code changes.
- **Change all imports of one program at once.** To Go the two names are two modules, so a value of one has another type than a value of the other.
