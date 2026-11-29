// Command verify checks generated MyGo update manifests against mygo.json without installing them.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/DeliciousBuding/didadesk/internal/updates"
)

func main() {
	directory := flag.String("directory", "", "directory containing MyGo update manifests and archives")
	configPath := flag.String("config", "mygo.json", "path to mygo.json")
	required := flag.Bool("required", false, "fail if no update-*.json manifests are present")
	flag.Parse()

	raw, err := os.ReadFile(*configPath)
	if err != nil {
		fail(err)
	}
	var config struct {
		Version string `json:"version"`
		Updates *struct {
			PublicKey string `json:"publicKey"`
			GitHub    string `json:"github"`
		} `json:"updates"`
	}
	if err := json.Unmarshal(raw, &config); err != nil {
		fail(err)
	}
	if config.Updates == nil || config.Updates.PublicKey == "" {
		fail(fmt.Errorf("signed release verification requires updates.publicKey in %s", *configPath))
	}
	count, err := updates.VerifyDirectory(*directory, config.Updates.PublicKey, config.Version, config.Updates.GitHub, *required)
	if err != nil {
		fail(err)
	}
	fmt.Printf("Verified %d signed MyGo update manifest(s).\n", count)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
