package main

import (
	"fmt"
	"log"
	"net/http"
	"os/exec"
	"time"

	"github.com/shellhub-io/shellhub/pkg/envs"
)

func main() {
	edition, err := envs.ParseEdition(envs.OS().Get("SHELLHUB_EDITION"))
	if err != nil {
		log.Fatalf("error: %v", err)
	}

	var specPath string

	switch edition {
	case envs.Cloud:
		specPath = "spec/cloud-openapi.yaml"
	case envs.Enterprise:
		specPath = "spec/enterprise-openapi.yaml"
	default:
		specPath = "spec/community-openapi.yaml"
	}

	fmt.Printf("info: generating OpenAPI server from %s (edition: %s)\n", specPath, edition) //nolint:forbidigo // this is the generator's own progress output

	if err := exec.Command("redocly", "bundle", specPath, "-o", "static/openapi.json").Run(); err != nil { //nolint:noctx,gosec // a one-shot step that nothing cancels, run on paths set here
		log.Fatalf("error: failed to bundle the openapi spec: %v", err)
	}

	customerAPI := string(edition) + "-customer@v1"
	if err := exec.Command("redocly", "bundle", customerAPI, "-o", "static/customer.json").Run(); err != nil { //nolint:noctx,gosec // a one-shot step that nothing cancels, run on names set here
		log.Printf("warning: failed to bundle the customer OpenAPI preview (%s): %v", customerAPI, err)
	}

	mux := http.NewServeMux()

	fileServer := http.FileServer(http.Dir("./static"))
	mux.Handle("/openapi/", http.StripPrefix("/openapi/", fileServer))

	log.Printf("info: OpenAPI server started (edition: %s)\n", edition)

	server := &http.Server{Addr: ":8080", Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	if err := server.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
