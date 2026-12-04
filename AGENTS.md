# Repository Agent Guidelines

## Module Structure

All new business modules MUST live under `internal/module/<module>` and follow
`internal/module/drive` as the canonical layout.

```text
internal/module/<module>/
|-- dao.go               # data-access contracts for database, cache, and other stores
|-- dao_mock.go          # generated GoMock implementations; never hand-edit
|-- service.go           # module service contract
|-- service_mock.go      # generated GoMock implementation; never hand-edit
|-- model/
|   `-- <entity>.go      # persistence model, enums, table name, and filter
|-- dao/
|   |-- dao.go           # dependency-injection registration
|   |-- <entity>.go      # concrete GORM DAO implementation
|   `-- <cache>.go       # concrete cache-backed DAO implementation
`-- service/
    `-- <service>.go     # concrete service implementation and constructor
```

Use a singular, lowercase module directory and package name. Keep transport,
HTTP, RPC, and configuration types outside the module. Protocol conversion
belongs in `internal/transport`; application wiring belongs in `internal/app`.
Reusable infrastructure contracts and implementations belong in `pkg/<capability>`;
for example, object storage belongs in `pkg/storage`, not under a business
module.

Frontend/backend application APIs MUST use ConnectRPC with shared schemas in
the `proto/syncnest/` `syncnest-proto` Git submodule. The parent `proto/`
directory belongs to this repository and may contain server-owned schemas.
Change shared schemas in the submodule repository, then update its commit; do
not edit the submodule only from the server repository. Do not add ad hoc REST
endpoints or hand-written JSON clients when a ConnectRPC service can express
the operation. Authenticated raw HTTP endpoints are permitted only as the
binary file data plane after a ConnectRPC method has created or authorized the
transfer; metadata, lifecycle transitions, and other application operations
remain ConnectRPC APIs. Generate Go and TypeScript types with `make generate`
after every protocol or submodule update.

## Dependency Direction

Preserve these dependency boundaries:

```text
transport   -> module contracts
app         -> config registration + dao/service constructors
config      -> shared pkg constructors
module root -> model + pkg/db
service     -> module contracts + model + shared pkg contracts
dao         -> module contracts + model + shared data packages + drivers
model       -> pkg/db
```

- The module root owns module-specific service and DAO interfaces. Callers
  depend on these interfaces, not on concrete DAO or service types.
- Shared infrastructure packages own their contracts and implementations. A
  module that stores object content depends on `storage.ObjectStorage` from
  `pkg/storage`; it MUST NOT redefine that contract or place a storage backend
  under the module.
- The root package MUST NOT import its `dao` implementation package; this avoids
  an import cycle and keeps persistence replaceable.
- Concrete services and their constructors MUST live in the module's `service`
  subpackage. Do not put service implementations in the module root.
- The `model` package MUST NOT import `dao`, transport, or application packages.
- Cross-module access should go through the other module's exported contracts,
  not through its concrete persistence implementation.
- `internal/config` registers shared infrastructure providers such as GORM,
  cache, and object storage. `internal/app` composes modules and transports and
  MUST NOT construct those providers itself.

## Shared Infrastructure

Keep reusable technical capabilities outside business modules. Object storage
uses this layout:

```text
pkg/storage/
|-- storage.go         # ObjectStorage contract and StoredObject value
|-- storage_mock.go    # generated GoMock implementation; never hand-edit
|-- local.go           # local filesystem implementation
`-- local_test.go
```

- Keep storage keys, checksums, sizes, and backend-neutral results in
  `pkg/storage`; keep drive ownership, Blob records, entries, and lifecycle
  rules in `internal/module/drive`.
- Add new storage backends to `pkg/storage` and select/register the concrete
  backend in `internal/config`.
- Generate storage mocks with `go generate ./pkg/storage` after changing the
  `ObjectStorage` interface.
- Business services depend on `storage.ObjectStorage`, never on `*storage.Local`
  or another concrete backend.

## Module Contracts

Define service contracts in the module-root `service.go` and all domain-facing
data-access contracts in the module-root `dao.go`. DAO contracts include
database persistence, cache access, and other module-owned data operations.
Put each concrete service implementation and constructor under `service/`;
never mix implementation state into the root contract file.
Add a `go:generate` directive above the package declaration in both files:

```go
//go:generate mockgen -source $GOFILE -destination ./service_mock.go -package $GOPACKAGE
```

Use the same directive with `dao_mock.go` in `dao.go`. Generated mock files are
generated source: regenerate them after changing an interface and never edit
them manually.

DAO interfaces should expose operations in domain terms, independent of whether
the implementation uses a database, cache, or another backing store:

- Accept `context.Context` as the first argument for data-access operations.
- Keep cache access contracts such as `SessionCacheDAO` in the module root;
  concrete implementations under `dao/` may adapt the generic `pkg/cache.Cache`
  contract.
- Return module model types rather than Redis, GORM, or backend-specific types.
- Keep transactions, cache key formats, serialization, and backend-specific
  details behind the DAO implementation.

For database-backed entity DAOs, use the shared database types consistently:

- Use `*model.<Entity>` and `*model.<Entity>Filter` in signatures.
- Use `db.Option` for optional query behavior.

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

Implement DAO contracts in `dao/<data-source>.go`. Database-backed entity DAOs
use the established pattern:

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
- Cache-backed DAOs depend on `pkg/cache.Cache` and own their domain key format,
  serialization, error translation, and atomic-operation semantics.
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
