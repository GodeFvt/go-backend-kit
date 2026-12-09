# Go Backend Kit

`bekit` creates feature-based Go backends with Echo, PostgreSQL, optional MongoDB per feature, versioned migrations and per-feature OpenAPI. The generator runs from any directory with Go installed. Use it in the folder where you want the new project to be created.

## Install

Install [Go 1.27 or newer](https://go.dev/dl/), then run this from PowerShell, Bash or your usual terminal:

```sh
go install github.com/GodeFvt/go-backend-kit/cmd/bekit@v0.1.0
bekit version
```

Go places the executable in `GOBIN` when configured, otherwise in the `bin` directory under `go env GOPATH`. Add that directory to your shell's PATH if it cannot find `bekit`.

**PowerShell, current session**

```powershell
$bin = go env GOBIN
if (-not $bin) { $bin = Join-Path (go env GOPATH) 'bin' }
$env:Path = "$bin;$env:Path"
bekit version
```

**Bash or Zsh, current session**

```sh
bin="$(go env GOBIN)"
export PATH="${bin:-$(go env GOPATH)/bin}:$PATH"
bekit version
```

Save the PATH change to your shell profile or Windows user PATH for future sessions. For a one-off invocation without adding a binary to PATH, use `go run github.com/GodeFvt/go-backend-kit/cmd/bekit@v0.1.0 help`.

## Create and extend a project

```sh
bekit new inventory-api --module github.com/your-org/inventory-api
cd inventory-api
bekit add feature products
bekit add feature auditlogs --db mongo
bekit docs bundle
```

`new` creates a fresh Go module in the destination directory. PostgreSQL features use SQLx by default. Add `--postgres-access gorm` to the `new` command to use GORM. Each MongoDB feature uses the official MongoDB Go driver. The app opens only the databases its features require. The generated README covers Docker Compose, applying migrations, HTTP requests and Swagger UI.

`bekit add grpc products` adds a Protobuf contract and a gRPC adapter to an existing feature. Its RPC calls the same use case as the Echo handler. Install the Protobuf tools listed in the generated `docs/grpc.md` before running this command.

## Documentation in every generated project

- `README.md` for setup and first request
- `docs/project-structure.md` for each layer and how to write a feature spec
- `docs/migrations.md` for PostgreSQL and MongoDB installation, examples, applying and rolling back
- `docs/swagger.md` for authoring and bundling OpenAPI
- `docs/grpc.md` for extending an existing feature with gRPC
- `docs/specs/` for examples of feature contracts
