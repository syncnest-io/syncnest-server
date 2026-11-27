# Repository Agent Guidelines

## Module Structure

All new business modules MUST live under `internal/module/<module>` and follow
`internal/module/drive` as the canonical layout.

```text
internal/module/<module>/
|-- dao.go               # DAO contracts owned by the module package
|-- dao_mock.go          # generated GoMock implementations; never hand-edit
|-- service.go           # module service contract
|-- service_mock.go      # generated GoMock implementation; never hand-edit
|-- model/
|   `-- <entity>.go      # persistence model, enums, table name, and filter
|-- dao/
|   |-- dao.go           # dependency-injection registration
|   `-- <entity>.go      # concrete GORM DAO implementation
`-- service/
    `-- <service>.go     # concrete service implementation and constructor
```

Use a singular, lowercase module directory and package name. Keep transport,
HTTP, RPC, and configuration types outside the module. Protocol conversion
belongs in `internal/transport`; application wiring belongs in `internal/app`.

Frontend/backend application APIs MUST use ConnectRPC with schemas defined in
`proto/`. Do not add ad hoc REST endpoints or hand-written JSON clients when a
ConnectRPC service can express the operation. Generate Go and TypeScript types
with `buf generate` after every protocol change.

## Dependency Direction

Preserve these dependency boundaries:

```text
transport   -> module contracts
app         -> dao/service constructors
module root -> model + pkg/db
service     -> module contracts + model
dao         -> module contracts + model + pkg/db + GORM
model       -> pkg/db
```

- The module root owns interfaces. Callers depend on these interfaces, not on
  concrete DAO types.
- The root package MUST NOT import its `dao` implementation package; this avoids
  an import cycle and keeps persistence replaceable.
- Concrete services and their constructors MUST live in the module's `service`
  subpackage. Do not put service implementations in the module root.
- The `model` package MUST NOT import `dao`, transport, or application packages.
- Cross-module access should go through the other module's exported contracts,
  not through its concrete persistence implementation.

## Module Contracts

Define service contracts in the module-root `service.go` and persistence
contracts in the module-root `dao.go`. Put each concrete service implementation
and constructor under `service/`; never mix implementation state into the root
contract file.
Add a `go:generate` directive above the package declaration in both files:

```go
//go:generate mockgen -source $GOFILE -destination ./service_mock.go -package $GOPACKAGE
```

Use the same directive with `dao_mock.go` in `dao.go`. Generated mock files are
generated source: regenerate them after changing an interface and never edit
them manually.

DAO interfaces should expose the operations needed by the domain and use the
shared database types consistently:

- Accept `context.Context` as the first argument for database operations.
- Use `*model.<Entity>` and `*model.<Entity>Filter` in signatures.
- Use `db.Option` for optional query behavior.
- Return module model types rather than GORM types.
- Keep transactions and GORM-specific details behind the DAO implementation.

## Models

Create one file per entity in `model/`. Each entity should follow the drive
models:

- Embed `db.Model` for the common ID and timestamps.
- Define `TableName()` explicitly and prefix the table with the module name,
  for example `drive_entries`.
- Keep status and kind values in typed string enums beside the owning model.
- Define a matching `<Entity>Filter` using `db.F[T]` fields.
- Add explicit GORM column types, nullability, defaults, indexes, and unique
  indexes. Use `uk_<module>_...` for unique indexes and `idx_<module>_...` for
  non-unique indexes.
- Encode `int64` IDs as JSON strings with `json:"<name>,string"` when they can
  reach JavaScript clients.
- Use nullable database types such as `sql.NullTime` when null has domain
  meaning; do not overload zero values.
- Document invariants that are not obvious from types or indexes, especially
  ownership, idempotency, and lifecycle transitions.

## DAO Implementations

Implement each entity DAO in `dao/<entity>.go` using the established pattern:

```go
type EntryDao struct {
	*db.BaseDAO[model.Entry, model.EntryFilter]
}

func NewEntryDao(i do.Injector) (drive.EntryDAO, error) {
	dbConn := do.MustInvoke[*gorm.DB](i)
	return &EntryDao{
		BaseDAO: db.NewBaseDAO[model.Entry, model.EntryFilter](dbConn),
	}, nil
}
```

- Embed `db.BaseDAO[model.<Entity>, model.<Entity>Filter]` instead of repeating
  generic CRUD code.
- Name the contract `<Entity>DAO`, the concrete type `<Entity>Dao`, and the
  constructor `New<Entity>Dao` to match the existing module convention.
- Constructors accept `do.Injector`, resolve `*gorm.DB`, and return the module
  interface plus an error.
- Put entity-specific queries on the concrete DAO only after adding the method
  to the module-owned interface.
- Register every constructor in `dao/dao.go` through a single `Init` function:

```go
func Init(i do.Injector) {
	do.Provide(i, NewEntryDao)
}
```

## Adding A Module Or Entity

When creating a module:

1. Create the root contracts and their `go:generate` directives.
2. Add the `model`, `dao`, and `service` subpackages with the structure above.
3. Register all DAO constructors in `dao.Init`.
4. Put concrete service constructors in `service/` and call them from
   `internal/app`; transport must receive root-package service contracts.
5. Generate mocks with `go generate ./internal/module/<module>/...`.
6. Format and verify with `gofmt` and `go test ./...`.

When adding an entity to an existing module:

1. Add `model/<entity>.go` with the model, table name, enums, and filter.
2. Add its DAO interface to the module root `dao.go`.
3. Add `dao/<entity>.go` using `db.BaseDAO`.
4. Register the constructor in `dao/dao.go`.
5. Regenerate mocks and run the full Go test suite.

Keep generated mocks, unrelated refactors, transport changes, and schema changes
out of a module change unless they are required by the new domain behavior.
