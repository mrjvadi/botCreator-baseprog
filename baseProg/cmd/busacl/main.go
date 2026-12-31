// Command busacl provisions bus identities and renders the NATS
// server authorization block from the edge registry
// (LAW-BASEPROG-INTERNAL-12). It never prints a seed.
//
//	busacl keygen -dir <identity-root>  create missing seeds (0600)
//	                                    in split bundle directories
//	busacl config -registry <file>      print server authorization block
//	busacl edges                        print the edge map as markdown
//
// Bundles under the identity root are app/ (platform, traffic, and
// the 12 services), admin-panel/ (only the panel seed), and
// creatorbot/ (only the consumer seed); each also gets registry.json
// (public keys only). Only one bundle is mounted into a process, so
// the app never holds the panel/consumer seed and the panel never
// holds a service seed. keygen refuses to overwrite an existing
// seed: rotation is deleting one bundle seed, re-running keygen,
// regenerating the server config, and reloading the bus — one
// identity at a time. A legacy flat seed in the root is migrated
// into its bundle and removed from the root.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/nats-io/nkeys"

	"baseprog/internal/platform/busid"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: busacl keygen|config|edges")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "keygen":
		err = keygen(os.Args[2:])
	case "config":
		err = config(os.Args[2:])
	case "edges":
		edges()
	default:
		fmt.Fprintln(os.Stderr, "usage: busacl keygen|config|edges")
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "busacl:", err)
		os.Exit(1)
	}
}

// loadProjects registers consumer projects from the same registry
// config the server reads (BASEPROG_NIL_PROJECTS_FILE shape), so each
// project gets its own credential bundle and server ACL edges.
func loadProjects(path string) ([]string, error) {
	if path == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfgs []struct {
		ProjectID string   `json:"project_id"`
		Scopes    []string `json:"scopes"`
		Instances []string `json:"instances"`
	}
	if err := json.Unmarshal(raw, &cfgs); err != nil {
		return nil, fmt.Errorf("project registry config invalid")
	}
	var ids []string
	for _, c := range cfgs {
		// Creatorbot included: each registered instance gets its own
		// credential bundle and scope-limited nil ACL (round 3).
		if err := busid.RegisterConsumerProject(c.ProjectID, c.Scopes, c.Instances); err != nil {
			return nil, err
		}
		for _, inst := range c.Instances {
			ids = append(ids, busid.ConsumerIdentity(c.ProjectID, inst))
		}
	}
	return ids, nil
}

func keygen(args []string) error {
	fs := flag.NewFlagSet("keygen", flag.ContinueOnError)
	dir := fs.String("dir", "", "identity root directory")
	projects := fs.String("projects", "", "consumer project registry config file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *dir == "" {
		return fmt.Errorf("-dir is required")
	}
	projectIDs, err := loadProjects(*projects)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(*dir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(*dir, 0o700); err != nil {
		return err
	}
	bundles := append([]string{"app", busid.AdminPanel, busid.CreatorBot}, projectIDs...)
	bundleDir := map[string]string{}
	for _, bundle := range bundles {
		path := filepath.Join(*dir, bundle)
		if err := os.MkdirAll(path, 0o700); err != nil {
			return err
		}
		if err := os.Chmod(path, 0o700); err != nil {
			return err
		}
		bundleDir[bundle] = path
	}
	bundleOf := func(id string) string {
		switch id {
		case busid.AdminPanel:
			return busid.AdminPanel
		case busid.CreatorBot:
			return busid.CreatorBot
		default:
			if _, _, isInstance := busid.ConsumerIdentityProject(id); isInstance {
				return id // own bundle per consumer project instance
			}
			return "app"
		}
	}
	reg := busid.Registry{Keys: map[string]string{}}
	for _, id := range busid.IdentitiesList() {
		bundle := bundleOf(id)
		path := filepath.Join(bundleDir[bundle], id+".seed")
		flatPath := filepath.Join(*dir, id+".seed")
		if _, err := os.Stat(path); err == nil {
			signer, err := busid.LoadSigner(bundleDir[bundle], id)
			if err != nil {
				return err
			}
			if _, flatErr := os.Stat(flatPath); flatErr == nil {
				flatSigner, err := busid.LoadSigner(*dir, id)
				if err != nil {
					return err
				}
				if flatSigner.PublicKey() != signer.PublicKey() {
					return fmt.Errorf("identity %s has different flat and bundle seeds; resolve manually", id)
				}
				if err := os.Remove(flatPath); err != nil {
					return err
				}
			}
			reg.Keys[id] = signer.PublicKey()
			continue
		} else if !os.IsNotExist(err) {
			return err
		}
		if _, err := os.Stat(flatPath); err == nil {
			// Legacy flat layout: validate, then move the one seed
			// into its bundle so the root stops holding every seed.
			signer, err := busid.LoadSigner(*dir, id)
			if err != nil {
				return err
			}
			if err := os.Rename(flatPath, path); err != nil {
				return err
			}
			if err := os.Chmod(path, 0o600); err != nil {
				return err
			}
			reg.Keys[id] = signer.PublicKey()
			fmt.Printf("migrated identity %s to bundle %s\n", id, bundle)
			continue
		} else if !os.IsNotExist(err) {
			return err
		}
		kp, err := nkeys.CreateUser()
		if err != nil {
			return err
		}
		seed, err := kp.Seed()
		if err != nil {
			return err
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		if _, err := f.Write(append(seed, '\n')); err != nil {
			f.Close()
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
		pub, err := kp.PublicKey()
		if err != nil {
			return err
		}
		reg.Keys[id] = pub
		fmt.Printf("created identity %s in bundle %s\n", id, bundle)
	}
	if err := reg.Validate(); err != nil {
		return err
	}
	if err := reg.Require(busid.IdentitiesList()...); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(reg, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	for _, bundle := range append([]string{""}, bundles...) {
		targetDir := *dir
		if bundle != "" {
			targetDir = bundleDir[bundle]
		}
		if err := writeFileAtomic(filepath.Join(targetDir, "registry.json"), raw, 0o644); err != nil {
			return err
		}
	}
	fmt.Printf("registry.json written for %d identities (public keys only) in %d bundles\n", len(reg.Keys), len(bundles))
	return nil
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".registry-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func config(args []string) error {
	fs := flag.NewFlagSet("config", flag.ContinueOnError)
	path := fs.String("registry", "", "registry.json path")
	projects := fs.String("projects", "", "consumer project registry config file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if _, err := loadProjects(*projects); err != nil {
		return err
	}
	if *path == "" {
		return fmt.Errorf("-registry is required")
	}
	reg, err := busid.LoadRegistry(*path)
	if err != nil {
		return err
	}
	out, err := busid.ServerConfig(reg)
	if err != nil {
		return err
	}
	fmt.Print(out)
	return nil
}

func edges() {
	edges := busid.EdgesList()
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].From != edges[j].From {
			return edges[i].From < edges[j].From
		}
		return edges[i].Subject < edges[j].Subject
	})
	fmt.Println("| From | To / subscribers | Subject | Action | Risk | Limit |")
	fmt.Println("|---|---|---|---|---|---|")
	for _, e := range edges {
		to := e.To
		if to == "" {
			to = fmt.Sprintf("%v", e.Subscribers)
		}
		fmt.Printf("| %s | %s | %s | %s | %s | %s |\n", e.From, to, e.Subject, e.Action, e.Risk, e.Limit)
	}
}
