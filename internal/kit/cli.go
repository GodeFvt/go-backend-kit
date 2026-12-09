package kit

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
)

const help = `Go Backend Kit

Usage:
  bekit new <project-dir> --module <module-path> [--postgres-access sqlx|gorm] [--redis] [--cookies]
  bekit add feature <name> [--db postgres|mongo]
  bekit add grpc <feature>
  bekit add redis
  bekit add cookies
  bekit docs bundle
  bekit version

Run add and docs commands from the generated project root.
`

func Run(ctx context.Context, args []string, output io.Writer) error {
	if len(args) == 0 {
		_, err := io.WriteString(output, help)
		return err
	}
	switch args[0] {
	case "help", "-h", "--help":
		_, err := io.WriteString(output, help)
		return err
	case "version", "--version":
		version := "(development)"
		if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
			version = info.Main.Version
		}
		_, err := fmt.Fprintln(output, version)
		return err
	case "new":
		return runNew(ctx, args[1:], output)
	case "add":
		return runAdd(ctx, args[1:], output)
	case "docs":
		if len(args) == 2 && args[1] == "bundle" {
			return runBundle(ctx, output)
		}
	}
	return fmt.Errorf("unknown command or arguments, run bekit help")
}

func runNew(ctx context.Context, args []string, output io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: bekit new <project-dir> --module <module-path> [--postgres-access sqlx|gorm] [--redis] [--cookies]")
	}
	flags := flag.NewFlagSet("new", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	module := flags.String("module", "", "Go module path")
	access := flags.String("postgres-access", "sqlx", "PostgreSQL access: sqlx or gorm")
	redis := flags.Bool("redis", false, "enable Redis")
	cookies := flags.Bool("cookies", false, "enable HTTP cookie helpers and preference example")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %v", flags.Args())
	}
	target, err := newProject(ctx, args[0], *module, *access, integrationOptions{Redis: *redis, Cookies: *cookies})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(output, "Created %s\nNext: cd %q and follow README.md.\n", target, target)
	return err
}

func runAdd(ctx context.Context, args []string, output io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: bekit add feature, grpc, redis or cookies; run bekit help")
	}
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	switch args[0] {
	case "feature":
		if len(args) < 2 {
			return fmt.Errorf("usage: bekit add feature <name> [--db postgres|mongo]")
		}
		flags := flag.NewFlagSet("feature", flag.ContinueOnError)
		flags.SetOutput(io.Discard)
		db := flags.String("db", "postgres", "postgres or mongo")
		if err := flags.Parse(args[2:]); err != nil {
			return err
		}
		if flags.NArg() != 0 {
			return fmt.Errorf("unexpected arguments: %v", flags.Args())
		}
		if err := addFeature(ctx, root, args[1], *db); err != nil {
			return err
		}
		_, err = fmt.Fprintf(output, "Added %s using %s. Apply its migration before starting the API.\n", args[1], *db)
		return err
	case "grpc":
		if len(args) != 2 {
			return fmt.Errorf("usage: bekit add grpc <feature>")
		}
		if err := addGRPC(ctx, root, args[1]); err != nil {
			return err
		}
		_, err = fmt.Fprintf(output, "Added gRPC for %s. See docs/grpc.md.\n", args[1])
		return err
	case "redis", "cookies":
		if len(args) != 1 {
			return fmt.Errorf("usage: bekit add %s", args[0])
		}
		if err := addIntegration(ctx, root, args[0]); err != nil {
			return err
		}
		_, err = fmt.Fprintf(output, "Added %s. See docs/%s.md.\n", args[0], args[0])
		return err
	default:
		return fmt.Errorf("unknown add command %q", args[0])
	}
}

func runBundle(ctx context.Context, output io.Writer) error {
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	if err := rebuildBundle(ctx, root); err != nil {
		return err
	}
	_, err = fmt.Fprintln(output, "Wrote api-spec/openapi_bundle.json and api-spec/openapi_bundle.yml.")
	return err
}
