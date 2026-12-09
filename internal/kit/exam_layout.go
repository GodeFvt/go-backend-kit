package kit

// The current layout mirrors the versioned contracts, routes, and models used by
// exam-booking-service. Older manifests still select their original layout.
var examProjectTemplates = map[string]string{
	"go.mod":                        "project/go.mod.tmpl",
	".gitignore":                    "project/gitignore.tmpl",
	".env.example":                  "exam/env-example.tmpl",
	".dockerignore":                 "exam/dockerignore.tmpl",
	"docker-compose.yml":            "exam/compose.yml.tmpl",
	"Dockerfile-development":        "exam/Dockerfile-development.tmpl",
	"Dockerfile-production":         "exam/Dockerfile-production.tmpl",
	"Makefile":                      "exam/Makefile.tmpl",
	"main.go":                       "exam/main.go.tmpl",
	"server.go":                     "exam/server.go.tmpl",
	"connections.go":                "exam/connections.go.tmpl",
	"route/v1/route.go":             "exam/route.go.tmpl",
	"constants/constants.go":        "exam/constants.go.tmpl",
	"constants/errors.go":           "exam/errors.go.tmpl",
	"errs/error.go":                 "exam/error.go.tmpl",
	"middleware/middleware.go":      "exam/middleware.go.tmpl",
	"utils/validation/http.go":      "exam/validation.go.tmpl",
	"utils/psql/client.go":          "exam/psql.go.tmpl",
	"utils/mongodb/client.go":       "exam/mongo.go.tmpl",
	"api-spec/openapi.yml":          "project/openapi.yml.tmpl",
	"api-spec/components/error.yml": "project/error.yml.tmpl",
	"assets/swagger/index.html":     "exam/swagger.html.tmpl",
	"proto/.gitkeep":                "exam/gitkeep.tmpl",
	"integration/api_test.go":       "exam/api_test.go.tmpl",
	"README.md":                     "exam/readme.md.tmpl",
	"docs/project-structure.md":     "exam/structure.md.tmpl",
	"docs/migrations.md":            "exam/migrations.md.tmpl",
	"docs/swagger.md":               "exam/swagger.md.tmpl",
	"docs/grpc.md":                  "exam/grpc.md.tmpl",
}

func examFeatureTemplates(f feature, variant string) map[string]string {
	const tmpl = "exam/feature/"
	base := "service/" + f.Name + "/v1/"
	specBase := "api-spec/" + f.Name + "/v1/"
	prefix := "psql"
	if f.DB == "mongo" {
		prefix = "mongo"
	}
	return map[string]string{
		"models/entity/" + f.Name + ".go":                               tmpl + "entity.go.tmpl",
		"models/dto/" + f.Name + "_dto.go":                              tmpl + "dto.go.tmpl",
		"models/filter/" + f.Name + "_filter.go":                        tmpl + "filter.go.tmpl",
		base + "handler.go":                                             tmpl + "handler-contract.go.tmpl",
		base + "usecase.go":                                             tmpl + "usecase-contract.go.tmpl",
		base + "repository.go":                                          tmpl + "repository-contract.go.tmpl",
		base + "handler/" + f.Name + "_handler.go":                      tmpl + "handler.go.tmpl",
		base + "handler/http.go":                                        tmpl + "response.go.tmpl",
		base + "usecase/" + f.Name + "_usecase.go":                      tmpl + "service.go.tmpl",
		base + "repository/" + prefix + "_" + f.Name + "_repository.go": tmpl + variant + ".go.tmpl",
		"route/v1/" + f.Name + "_route.go":                              tmpl + "route.go.tmpl",
		specBase + "openapi.yml":                                        tmpl + "openapi.yml.tmpl",
		specPath(f):                                                     tmpl + "path.yml.tmpl",
		specBase + "components/schemas/record.yml":                      "feature/record.yml.tmpl",
		"docs/specs/" + f.Name + ".md":                                  "feature/spec.md.tmpl",
	}
}
