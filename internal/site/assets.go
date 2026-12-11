package site

import (
	"fmt"
	"path"

	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/evanw/esbuild/pkg/api"
)

const (
	siteScript          = "assets/site.js"
	siteModuleNamespace = "embedded-site"
)

// NewAssets loads the site's fingerprinted MVC bundles.
// An invalid stylesheet manifest or JavaScript module prevents the site from starting.
func NewAssets(fs io.FS) (*mvc.Assets, error) {
	script, err := bundleSiteScript(fs)
	if err != nil {
		return nil, err
	}

	assets := []mvc.Asset{
		{Name: "site.css", Manifest: "assets/site.css.tmpl"},
		{Name: "site.js", File: siteScript},
	}

	files := siteAssetFiles{FS: fs, script: script}
	return mvc.NewAssets(files, "/assets", assets, mvc.WithStaticUnauthenticated())
}

// siteAssetFiles supplies the bundled script when MVC reads its final asset bytes.
type siteAssetFiles struct {
	io.FS
	script []byte
}

func (f siteAssetFiles) ReadFile(name string) ([]byte, error) {
	if name == siteScript {
		return f.script, nil
	}

	return io.ReadFile(f.FS, name)
}

func bundleSiteScript(fs io.FS) ([]byte, error) {
	result := api.Build(api.BuildOptions{
		EntryPoints: []string{"assets/scripts/site.js"},
		Bundle:      true,
		Format:      api.FormatIIFE,
		LogLevel:    api.LogLevelSilent,
		LogOverride: map[string]api.LogLevel{"import-is-undefined": api.LogLevelError},
		Plugins:     []api.Plugin{siteModules(fs)},
	})
	if len(result.Errors) != 0 {
		messages := api.FormatMessages(result.Errors, api.FormatMessagesOptions{Kind: api.ErrorMessage})
		return nil, fmt.Errorf("bundle site JavaScript: %s", strings.TrimSpace(strings.Join("", messages...)))
	}

	return result.OutputFiles[0].Contents, nil
}

func siteModules(fs io.FS) api.Plugin {
	return api.Plugin{
		Name: siteModuleNamespace,
		Setup: func(build api.PluginBuild) {
			build.OnResolve(api.OnResolveOptions{Filter: ".*"}, resolveSiteModule)
			build.OnLoad(api.OnLoadOptions{Filter: ".*", Namespace: siteModuleNamespace}, func(args api.OnLoadArgs) (api.OnLoadResult, error) {
				return loadSiteModule(fs, args.Path)
			})
		},
	}
}

func resolveSiteModule(args api.OnResolveArgs) (api.OnResolveResult, error) {
	name := args.Path
	if args.Kind != api.ResolveEntryPoint {
		if !strings.HasPrefix(name, "./") && !strings.HasPrefix(name, "../") {
			return api.OnResolveResult{}, fmt.Errorf("site module import %q must be relative", name)
		}

		name = path.Join(path.Dir(args.Importer), name)
	}

	return api.OnResolveResult{Path: path.Clean(name), Namespace: siteModuleNamespace}, nil
}

func loadSiteModule(fs io.FS, name string) (api.OnLoadResult, error) {
	data, err := io.ReadFile(fs, name)
	if err != nil {
		return api.OnLoadResult{}, err
	}

	source := bytes.String(data)
	return api.OnLoadResult{Contents: &source, Loader: api.LoaderJS}, nil
}
